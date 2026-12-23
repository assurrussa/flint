"""Run an exact-tree release rehearsal without publishing or using application data."""
import argparse
from concurrent.futures import FIRST_COMPLETED, ThreadPoolExecutor, wait as wait_futures
from contextlib import nullcontext
from datetime import datetime, timezone
import functools
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import shutil
import subprocess
import tarfile
import tempfile
import threading
import time

from build_flint_assets import assets_digest, build_assets_module
from check_all import concurrency
from check_fast import MIN_FULL_UI, ensure_unfiltered_node
from fixture_env import fixture_environment
from release_candidate import ReleasedSeries, candidate_number, next_candidate, rehearsal_versions, select_candidate
from release_modules import MODULES
from release_policy import BASELINE, CHECKPOINT, PINS, SERIES, matches, stable_sources
from release_evidence import (CHECK_STAGES, CLIENTS, MODULE, PACKAGE_BASE, Invalid, require, sdk_archives,
                              validate, verify_browser_evidence, verify_upgrade_paths)
from release_fixtures import databases

ROOT = Path(__file__).resolve().parents[1]
TARGET = SERIES[MODULE]
ADAPTERS = {key: path for path, key in MODULES.items() if path != MODULE}
SQL = 'SQLite, PostgreSQL 17, MySQL 8.4'
UI = 'React, Vue'
# check-all owns the Go suite, generated assets, DataGrid, SQL browser runs
# and clean consumers. Never register those nested commands as separate runs.
CHECKS = {
    'check-all': ('A2 C2 C3 A6', f'Go, {SQL}, Redis 7, {UI}'),
    'test-import-restart': ('B3.4', 'SQLite panel and separate business database, worker processes'),
    'coverage-root': ('C1', 'SQLite'),
    'coverage-all': ('C1 C3.4', SQL + ', Redis 7'),
    'check-api': ('A3.1 A3.2 C3.3', 'Go, ' + UI),
    'test-integrations': ('B2.1 B2.2 B2.3 B2.4', 'Go, independent applications, combined application, Starter'),
    'test-first-login': ('A1 B1.3', 'Laravel Go ' + PINS['laravel'] + ', PostgreSQL 17, ' + UI),
    'test-generated-components': ('A4 B1.3', UI),
    'test-client-compatibility': ('A5', UI),
    'test-api-consumers': ('A3.3 A6.3 C3.3', 'Catalog, DataGrid, ' + UI),
    'test-sso': ('B1.2', 'SQLite, local AuthHub and OIDC fixtures, ' + UI),
    'test-upgrade-matrix': ('A7.3 A7.4 B1.3 B3', SQL + ', ' + UI),
}


def output(*args):
    return subprocess.check_output(args, stderr=subprocess.PIPE, text=True).strip()


def git(*args):
    return output('git', *args)


def identity():
    return dict(commit=git('rev-parse', 'HEAD'), tree=git('rev-parse', 'HEAD^{tree}'),
                dirty=bool(git('status', '--porcelain', '--untracked-files=all')))


def artifacts(head):
    hashes = {}
    for client in CLIENTS:
        scaffold_pkg = f'ui/scaffold/{client}/package.json'
        scaffold_data = Path(scaffold_pkg).read_bytes()
        require(scaffold_data == subprocess.check_output(['git', 'show', head + ':' + scaffold_pkg], stderr=subprocess.PIPE),
                'Artifact differs from the selected commit')
        hashes[scaffold_pkg] = hashlib.sha256(scaffold_data).hexdigest()

        for path in (f'ui/dist/{client}/flint-manifest.json',
                     f'ui/packages/flint-{client}/package.json',
                     f'ui/packages/flint-{client}-components/package.json',
                     f'ui/sdk/flint-{client}.tgz',
                     f'ui/sdk/flint-{client}-components.tgz'):
            target = Path(path)
            require(target.is_file(), 'Missing built UI artifact: ' + path)
            hashes[path] = hashlib.sha256(target.read_bytes()).hexdigest()

    with tempfile.TemporaryDirectory(prefix='flint-assets-check-') as staged:
        out = Path(staged) / 'flint-assets'
        build_assets_module(ROOT / 'ui' / 'dist', out)
        for client in CLIENTS:
            staged_manifest = out / client / 'dist' / 'flint-manifest.json'
            require(staged_manifest.is_file()
                    and staged_manifest.read_bytes() == Path(f'ui/dist/{client}/flint-manifest.json').read_bytes(),
                    'Staged flint-assets manifest mismatch for ' + client)
        hashes['flint-assets/sha256'] = assets_digest(out)
        hashes['flint-assets/go.mod'] = hashlib.sha256((out / 'go.mod').read_bytes()).hexdigest()
    return hashes


def _normalized_manifest_digest(path):
    target = Path(path)
    require(target.is_file(), 'Missing built UI artifact: ' + path)
    manifest = json.loads(target.read_text())
    manifest.pop('sdkVersion', None)
    manifest.pop('sdkFingerprint', None)
    return hashlib.sha256(
        json.dumps(manifest, sort_keys=True, separators=(',', ':'), ensure_ascii=False).encode()
    ).hexdigest()


def _normalized_package_json(raw):
    meta = json.loads(raw)
    meta.pop('version', None)
    if isinstance(meta.get('flint'), dict):
        meta['flint'].pop('sdkVersion', None)
        meta['flint'].pop('sdkFingerprint', None)
    return json.dumps(meta, sort_keys=True, separators=(',', ':'), ensure_ascii=False).encode()


def _normalized_archive_digest(pkg, path):
    target = Path(path)
    pkg_json_path = Path('ui/packages') / pkg / 'package.json'
    require(target.is_file(), 'Missing built UI artifact: ' + path)
    require(pkg_json_path.is_file(), 'Missing built UI artifact: ' + str(pkg_json_path))
    members = {}
    with tarfile.open(target, 'r:gz') as archive:
        for member in archive:
            if member.isdir():
                continue
            key = member.name.removeprefix('package/')
            if not member.isfile() or key == member.name or key in members or '..' in Path(key).parts:
                raise Invalid('Unexpected archive entry in ' + path)
            data = archive.extractfile(member).read()
            if key == 'package.json':
                require(data == pkg_json_path.read_bytes(), 'Staged package.json mismatch for ' + pkg)
                data = _normalized_package_json(data)
            members[key] = hashlib.sha256(data).hexdigest()
    return hashlib.sha256(json.dumps(members, sort_keys=True, separators=(',', ':')).encode()).hexdigest()


def content_proof(head):
    scaffold = {}
    manifests = {}
    archives = {}
    for client in CLIENTS:
        scaffold_pkg = f'ui/scaffold/{client}/package.json'
        scaffold_data = subprocess.check_output(['git', 'show', head + ':' + scaffold_pkg], stderr=subprocess.PIPE)
        scaffold[client] = hashlib.sha256(scaffold_data).hexdigest()
        manifests[client] = _normalized_manifest_digest(f'ui/dist/{client}/flint-manifest.json')
        for suffix in ('', '-components'):
            pkg = f'flint-{client}{suffix}'
            path = f'ui/sdk/{pkg}.tgz'
            archives[path] = _normalized_archive_digest(pkg, path)
    with tempfile.TemporaryDirectory(prefix='flint-assets-proof-') as staged:
        out = Path(staged) / 'flint-assets'
        build_assets_module(Path('ui/dist'), out)
        assets_go_mod = hashlib.sha256((out / 'go.mod').read_bytes()).hexdigest()
    return {
        'uiTree': git('rev-parse', head + ':ui'),
        'scaffold': scaffold,
        'flintAssetsGoMod': assets_go_mod,
        'manifests': manifests,
        'archives': archives,
    }


def expected_sdk_version(mode, tag, candidate_rc=None):
    if mode == 'published' and tag:
        return tag.removeprefix('v')
    if mode == 'local' and candidate_rc is not None and candidate_rc != '':
        return f"{PINS['sdk']}-rc.{candidate_number(candidate_rc)}"
    return PINS['sdk']


def versions(expected_sdk=None):
    expected_sdk = expected_sdk or PINS['sdk']
    go = output(os.environ.get('GO', 'go'), 'version').split()[2]
    laravel = output(os.environ.get('GO', 'go'), 'list', '-mod=readonly', '-m', '-f', '{{.Version}}', 'go.laravel.com')
    require(go == PINS['go'] and laravel == PINS['laravel'], 'Wrong Go or Laravel Go version')
    node, npm = output('node', '--version'), output(os.environ.get('NPM', 'npm'), '--version')
    require(re.fullmatch('v' + str(PINS['nodeMajor']) + r'\.\d+\.\d+', node) and re.fullmatch(r'\d+\.\d+\.\d+', npm), 'Check the selected Node version and npm')
    for client in CLIENTS:
        manifest = json.loads(Path(f'ui/dist/{client}/flint-manifest.json').read_text())
        require(manifest['client'] == client and manifest['sdkVersion'] == expected_sdk and manifest['contract'] == PINS['contract'],
                'Unexpected client, SDK or protocol')
    tools = dict(go=go, laravel=laravel, node=node, npm=npm, sdk=expected_sdk, contract=PINS['contract'],
                 template=PINS['template'], python=platform.python_version())
    for package in ('react', 'vue', 'typescript', 'vite', '@playwright/test'):
        root = 'examples/starter/web' if package == '@playwright/test' else 'ui'
        version = json.loads(Path(root, 'node_modules', package, 'package.json').read_text())['version']
        require(re.fullmatch(r'\d+\.\d+\.\d+', version), 'Unexpected client dependency')
        tools[package] = version
    return tools


def comparison(head, tag, preflight=False):
    """Only a documentation-only promotion of the latest RC is eligible."""
    if tag:
        require(matches(MODULE, tag), 'Invalid release tag')
        try:
            tagged = git('rev-parse', '--verify', 'refs/tags/' + tag + '^{commit}')
        except subprocess.CalledProcessError as error:
            raise Invalid('Missing core release tag. Fetch the published tags first.') from error
        require(tagged == head, 'Core release tag does not match HEAD')
    if tag == TARGET or preflight:
        labels = git('tag', '--list', TARGET + '-rc.*').splitlines()
        candidates = [v for v in labels if matches(MODULE, v) and '-rc.' in v]
        require(candidates, 'Stable requires a verified RC')
        previous = max(candidates, key=lambda s: int(s.split('.')[-1]))
        base = git('rev-parse', 'refs/tags/' + previous + '^{commit}')
        git('merge-base', '--is-ancestor', base, head)
        changes = git('diff', '--name-only', '--no-renames', '-z', base, head).strip('\0').split('\0')
        require(all(path in ('', 'README.md', 'CHANGELOG.md', 'SECURITY.md') or
                    re.fullmatch(r'docs/(?:ru/)?[^/]+\.md', path) for path in changes),
                'Executable or migration changes since RC require a new RC')
        return base, previous
    base, previous = upgrade_sources(head)[0]
    return base, previous


def upgrade_sources(head):
    # Pin the schema checkpoints separately from published version history.
    tags = git('tag', '--merged', head, '--list', 'v*').splitlines()
    try:
        labels = stable_sources(tags, PINS['upgradeFrom'], TARGET)
    except ValueError as error:
        raise Invalid(str(error)) from error
    sources = [(git('rev-parse', '--verify', 'refs/tags/' + label + '^{commit}'), label)
               for label in labels] or (
                   [(BASELINE, None)] if BASELINE == CHECKPOINT else [(BASELINE, None), (CHECKPOINT, None)]
               )
    for commit, _ in sources:
        git('merge-base', '--is-ancestor', commit, head)
    return sources


def comparison_for(report):
    # Promotion checks the RC. Migration checks still use the stable sources.
    return comparison(report['commit'], report['tag'], preflight=report.get('promotion', False))


def source_records(commit):
    return [dict(commit=sha, tag=tag) for sha, tag in upgrade_sources(commit)]


def adapter_commits(tag, requested):
    require(isinstance(requested, dict) and requested.keys() == ADAPTERS.keys()
            and all(matches(ADAPTERS[key], version) for key, version in requested.items()),
            'Pin every adapter to a version of the selected release series')
    # Each module numbers its candidates independently, but promotion covers the whole set.
    require(all(('-rc.' in v) == ('-rc.' in tag) for v in requested.values()),
            'Core and adapter versions must all be RC or all be stable')
    commits = {}
    for key, module in ADAPTERS.items():
        ref = 'refs/tags/' + module.removeprefix(MODULE + '/') + '/' + requested[key] + '^{commit}'
        try:
            revision = git('rev-parse', '--verify', ref)
        except subprocess.CalledProcessError as error:
            raise Invalid(f'Missing release tag for {module}. Fetch the published tags first.') from error
        require(re.fullmatch(r'[a-f0-9]{40}(?:[a-f0-9]{24})?', revision), 'Invalid adapter commit')
        commits[module] = revision
    return commits


def verify_adapter_tags(report):
    current = adapter_commits(report['tag'], report.get('requestedAdapters'))
    require(current == report.get('adapterCommits'), 'Adapter tag changed or missing from report')


def initialize(report, candidate_rc=None):
    report.update(identity())
    require(not report['dirty'], 'Dirty checkout')
    mode = os.environ.get('FLINT_RELEASE_MODE', 'local')
    tag = os.environ.get('FLINT_RELEASE') or None
    if candidate_rc is None:
        candidate_rc = os.environ.get('FLINT_CANDIDATE_RC') or None
    elif candidate_rc == '':
        candidate_rc = None
    require((mode == 'local' and not tag) or (mode == 'published' and tag and matches(MODULE, tag)),
            'Expected local without tag or published with exact version')
    require(not (candidate_rc is not None and mode == 'published'),
            'Cannot select a local candidate RC in published mode')
    promotion = bool(os.environ.get('FLINT_RC_REPORT'))
    require(not promotion or mode == 'local' or tag == TARGET, 'RC evidence applies only to stable promotion')
    require(not (candidate_rc is not None and promotion),
            'Cannot combine local candidate RC selection with stable promotion')
    report.update(mode=mode, tag=tag, promotion=promotion, pins=PINS)
    if candidate_rc is not None:
        report['candidateRC'] = candidate_rc
    report['base'], report['baseTag'] = comparison_for(report)
    report['packageBase'] = report['base'] if report['baseTag'] else PACKAGE_BASE
    report['upgradeSources'] = source_records(report['commit'])
    if mode == 'published':
        requested = {key: os.getenv(key, '') for key in ADAPTERS}
        report['adapterCommits'] = adapter_commits(tag, requested)
        report['requestedAdapters'] = requested
    report['pending'] = []
    if tag == TARGET or promotion:
        verify_rc(report)
    if mode == 'local':
        try:
            report['rehearsalVersions'] = rehearsal_versions(git('tag', '--list').splitlines(), candidate_rc,
                                                            promotion=promotion)
        except ReleasedSeries:
            raise
        except ValueError as error:
            raise Invalid(str(error)) from error
        report['pending'].append(dict(criteria=['B2.1'], reason='Local archives only. Repeat on published tags.'))
    if tag != TARGET:
        report['pending'].append(dict(criteria=['B1.4'], reason='Compare the stable candidate with the verified RC.'))
    report['artifacts'] = artifacts(report['commit'])
    report['contentProof'] = content_proof(report['commit'])
    try:
        expected_sdk = expected_sdk_version(mode, tag, candidate_rc)
    except ValueError as error:
        raise Invalid(str(error)) from error
    report['versions'] = versions(expected_sdk)
    for row in report['checks']:
        row['commit'] = report['commit']
        if mode == 'local' and row['name'] == 'test-integrations':
            row['criteria'].remove('B2.1')
        if row['name'] in ('check-api', 'test-api-consumers'):
            row['command'] += ' FLINT_API_BASE=' + report['base']
            row['command'] += ' FLINT_API_COMPONENT_BASE=' + report['packageBase']
        if row['name'] == 'test-api-consumers':
            row['command'] += ' FLINT_API_CATALOG_BASE=' + report['base']
        if row['name'] == 'test-upgrade-matrix':
            row['commands'] = [f"make test-upgrade-matrix FLINT_TEST_UPGRADE_FROM={source['commit']} "
                               f"FLINT_TEST_UPGRADE_TO={report['commit']}" for source in report['upgradeSources']]
            row['command'] = ' && '.join(row['commands'])


def unchanged(report):
    actual = identity()
    require(actual == {key: report[key] for key in actual} and not actual['dirty'], 'Checkout changed')
    require(artifacts(actual['commit']) == report['artifacts'], 'Artifact checksum changed')
    require(content_proof(actual['commit']) == report['contentProof'], 'Content proof changed')
    require(comparison_for(report) == (report['base'], report['baseTag']), 'Revision changed')
    require(report.get('upgradeSources') == source_records(report['commit']), 'Upgrade sources changed')
    if report['mode'] == 'published':
        verify_adapter_tags(report)
    else:
        try:
            proposed = rehearsal_versions(git('tag', '--list').splitlines(), report.get('candidateRC'),
                                          promotion=report.get('promotion', False))
        except ReleasedSeries:
            raise
        except ValueError as error:
            raise Invalid(str(error)) from error
        require(proposed == report['rehearsalVersions'],
                'Proposed RC versions changed during the checks')


def verify_files(report, directory, historical=False):
    rows = report['checks']
    baseline_sdks = None
    require([row['name'] for row in rows] == list(CHECKS) and all(
        row['status'] == 'pass' and row['commit'] == report['commit'] and row['evidence'] for row in rows),
        'Missing, skipped or failed required check')
    for row in rows:
        filename = row['name'] + '.json'
        path = directory / filename
        require(row['evidence'] == [filename] and not path.is_symlink() and path.is_file(),
                'Missing evidence file')
        data = path.read_bytes()
        require(hashlib.sha256(data).hexdigest() == row.get('sha256'), 'Evidence changed')
        record = json.loads(data)
        require(record['name'] == row['name'] and record['commit'] == report['commit'] and record['result'],
                'Incorrect evidence identity')
        result = record['result']
        if row['name'] == 'check-all':
            require(type(result.get('uiPassed')) is int and result['uiPassed'] >= MIN_FULL_UI,
                    'Incomplete UI suite')
            verify_browser_evidence(result.get('browser'))
        if row['name'] in ('check-api', 'test-api-consumers'):
            proof = sdk_archives(result, report, row['name'] == 'test-api-consumers', historical=historical)
            # A different UI tree can require rebuilding untracked archives.
            # The API comparison and the installed consumer must use the same baseline.
            before = {name: (item['before']['version'], item['before']['sha256'])
                      for name, item in proof['archives'].items()}
            require(baseline_sdks is None or before == baseline_sdks, 'Inconsistent baseline SDK archives')
            baseline_sdks = before
        if row['name'] == 'test-upgrade-matrix':
            verify_upgrade_paths(result, report)
        if report['mode'] == 'published':
            if row['name'] == 'test-first-login':
                require(result.get('version') == report['tag'], 'Missing external installation by tag')
            if row['name'] == 'test-integrations':
                require(result.get('published') is True, 'Missing external adapter installation')
                require(report.get('adapterCommits') and result.get('adapterCommits') == report['adapterCommits'],
                        'Published adapter commits differ from the checked tags')
                expected = {path: report['requestedAdapters'][key] for key, path in ADAPTERS.items()}
                expected[MODULE] = report['tag']
                require(result['versions'] == report['versions']['modules'] == expected, 'Wrong published adapter set')


def verify_rc(report):
    require(os.environ.get('FLINT_RC_REPORT'), 'Supply the published RC report before promotion')
    path = Path(os.environ['FLINT_RC_REPORT'])
    rc = json.loads(path.read_text())
    base, label = report['base'], report['baseTag']
    require(label and matches(MODULE, label) and '-rc.' in label and rc.get('pins') == PINS
            and rc['mode'] == 'published' and rc['tag'] == label
            and rc['passed'] is True and rc['dirty'] is False and rc['commit'] == base
            and rc['tree'] == git('rev-parse', base + '^{tree}'), 'Wrong RC report')
    expected_sdk = expected_sdk_version(report.get('mode', 'local'), report.get('tag'), report.get('candidateRC'))
    if rc.get('versions', {}).get('sdk') == expected_sdk:
        require(rc.get('artifacts') == artifacts(base), 'RC archives changed since verification')
    else:
        commit = report.get('commit', base)
        require(git('rev-parse', base + ':ui') == git('rev-parse', commit + ':ui'),
                'UI sources changed since RC')
        require(isinstance(rc.get('contentProof'), dict) and rc['contentProof'] == content_proof(commit),
                'RC content proof changed since verification')
    require(rc.get('upgradeSources') == source_records(base), 'RC upgrade sources changed')
    verify_adapter_tags(rc)
    verify_files(rc, path.parent, historical=True)


def write(path, data):
    tmp = path.with_suffix('.tmp')
    tmp.write_text(json.dumps(data, indent=2, ensure_ascii=False) + '\n')
    tmp.replace(path)


@functools.lru_cache(maxsize=4)
def _host_go_caches(go_bin):
    try:
        lines = subprocess.check_output(
            [go_bin, 'env', 'GOCACHE', 'GOMODCACHE'],
            stderr=subprocess.DEVNULL,
            text=True,
        ).splitlines()
    except (OSError, subprocess.CalledProcessError):
        return '', ''
    gocache = lines[0].strip() if len(lines) >= 1 else ''
    gomodcache = lines[1].strip() if len(lines) >= 2 else ''
    return gocache, gomodcache


def environment(report, work, name=None):
    env = fixture_environment('GO', 'NPM', 'GOLANGCI_LINT', 'FLINT_FIRST_LOGIN_TEMPLATE', 'FLINT_TEST_SERIAL',
                              'FLINT_CHECK_JOBS')
    for key in ('CACHE_STORE', 'FILESYSTEM_DISK', 'MAIL_MAILER', 'QUEUE_CONNECTION', 'GOFLAGS',
                'CI', 'PLAYWRIGHT_REPORTER', 'PLAYWRIGHT_JSON_OUTPUT_NAME', 'PLAYWRIGHT_JSON_OUTPUT_FILE'):
        env.pop(key, None)
    gocache, gomodcache = _host_go_caches(env.get('GO', 'go'))
    if not env.get('GOCACHE') and gocache:
        env['GOCACHE'] = gocache
    if not env.get('GOMODCACHE') and gomodcache:
        env['GOMODCACHE'] = gomodcache
    env.update(FLINT_REPORT_DIR=str(work), FLINT_API_BASE=report['base'], FLINT_API_CATALOG_BASE=report['base'],
               FLINT_API_COMPONENT_BASE=report['packageBase'],
               FLINT_TEST_UPGRADE_FROM=report['base'], FLINT_TEST_UPGRADE_TO=report['commit'],
               FLINT_RELEASE_MODE=report['mode'],
               FLINT_SDK_VERSION=expected_sdk_version(report['mode'], report['tag'], report.get('candidateRC')),
               GOTOOLCHAIN='local', GOENV='off', NO_COLOR='1')
    if report.get('candidateRC') is not None:
        env['FLINT_CANDIDATE_RC'] = str(report['candidateRC'])
    else:
        env.pop('FLINT_CANDIDATE_RC', None)
    if name == 'test-integrations' and report['mode'] == 'local' and report.get('promotion'):
        require(os.environ.get('FLINT_RC_REPORT'), 'Supply the published RC report before promotion')
        env['FLINT_RC_REPORT'] = str(Path(os.environ['FLINT_RC_REPORT']).resolve())
    jobs = concurrency(env)
    if jobs > 1:
        env.setdefault('GOMAXPROCS', str(max(3, (os.cpu_count() or 1) // min(jobs, 4))))
        if name == 'check-all' and 'FLINT_CHECK_JOBS' not in os.environ:
            env['FLINT_CHECK_JOBS'] = str(max(2, min(jobs, 3)))
    if report['mode'] == 'published':
        env.update(report['requestedAdapters'], FLINT_RELEASE=report['tag'])
    return env


def command_failure(code, log):
    # Expose a known failed target, never arbitrary command output or URLs.
    targets = {*CHECK_STAGES, 'test-consumer', 'check-common'}
    for line in log:
        failure = re.fullmatch(r'make(?:\[\d+\])?: \*\*\* \[(?:Makefile:\d+: )?([\w-]+)\] Error \d+', line.strip())
        if failure and failure[1] in targets:
            return f"Command failed (exit {code}) in {failure[1]}"
    return f"Command failed (exit {code})"


def execute(name, report, directory=None, shared=None):
    if name != 'test-upgrade-matrix':
        return run_case(name, report, directory=directory, shared=shared)

    def upgrade(source):
        print('Checking upgrade from', source['tag'] or source['commit'], flush=True)
        return run_case(name, report, source)

    # Separate revisions have private proxies, module caches, apps and SQL
    # containers. Keep the six recovery cases within each revision serial.
    sources = report['upgradeSources']
    if len(sources) > 1 and concurrency(os.environ) >= 4:
        with ThreadPoolExecutor(max_workers=2) as pool:
            return dict(paths=list(pool.map(upgrade, sources)))
    return dict(paths=list(map(upgrade, sources)))


def run_case(name, report, source=None, *, directory=None, shared=None):
    unchanged(report)
    with tempfile.TemporaryDirectory() as scratch:
        work = Path(scratch)
        current = dict(report, base=source['commit'], baseTag=source['tag']) if source else report
        env = environment(current, work, name=name)
        if shared and name == 'check-all':
            env['FLINT_CHECK_SHARE'] = str(shared)
            if report.get('starterReady'):
                env['FLINT_CHECK_WEB_BUILT'] = '1'
        if shared and name == 'test-sso' and (shared / 'fixtures.test').is_file():
            env['FLINT_TEST_FIXTURE_BIN'] = str(shared / 'fixtures.test')
        if shared and name == 'test-client-compatibility' and (shared / 'starter').is_file():
            env.update(FLINT_CHECK_SHARE=str(shared), FLINT_TEST_BROWSER_ASSETS_READY='1')
        with databases() if name in ('check-all', 'coverage-all') else nullcontext({}) as fixtures:
            log = []
            with subprocess.Popen(['make', name], env={**env, **fixtures}, text=True, errors='replace',
                                  stdout=subprocess.PIPE, stderr=subprocess.STDOUT) as proc:
                for line in proc.stdout:
                    log.append(line)
                    # Only known milestones go to the terminal. Test logs can contain private URLs.
                    stage = re.fullmatch(r'(?:Starting stage ([\w-]+)|Stage ([\w-]+) (?:pass|fail) \d+\.\d+s)', line.strip())
                    if stage and (stage[1] or stage[2]) in CHECK_STAGES:
                        print(name, line.strip(), flush=True)
                    elif re.fullmatch(r'(?:Running \d+ tests? using \d+ workers?|Testing [./\w-]+|'
                                    r'Checking (?:core|gouploads|mediaresizer|mcp|analytics|authhub|notifyhub|oidc|locks|joint|starter)|'
                                    r'--- FAIL: Test\w+ \([\d.s]+\)|\s*\d+ passed \([.\dms]+\)|'
                                    r'ℹ pass \d+|0 issues\.)', line.rstrip()):
                        print(name, line.strip(), flush=True)
            if proc.returncode:
                raise Invalid(command_failure(proc.returncode, log))
        result = validate(name, ''.join(log), work, current)
        if directory and name == 'test-integrations' and report['mode'] == 'local':
            # Retain the exact rehearsal already validated by this gate.
            candidate = json.loads((work / 'integrations.json').read_text())['candidate']
            write(directory / 'rehearsal.json', candidate)
            shutil.copytree(work / 'candidate', directory / 'candidate')
        if directory and name == 'check-all' and (work / 'accessibility').is_dir():
            shutil.copytree(work / 'accessibility', directory / 'accessibility')
    unchanged(report)
    return result


def run_checks(report, directory):
    with tempfile.TemporaryDirectory(prefix='flint-verified-build-') as shared:
        schedule(report, directory, Path(shared))


def schedule(report, directory, shared):
    lock = threading.Lock()

    def run(row):
        name = row['name']
        print('Starting', name, flush=True)
        start = time.monotonic()
        try:
            result = execute(name, report, directory, shared)
            filename = name + '.json'
            write(directory / filename, dict(commit=report['commit'], name=name, result=result))
            digest = hashlib.sha256((directory / filename).read_bytes()).hexdigest()
            update = dict(status='pass', evidence=[filename], sha256=digest, reason=None)
        except Invalid as error:
            update = dict(status='fail', reason=str(error))
        except Exception as error:
            update = dict(status='fail', reason='Execution or evidence error: ' + type(error).__name__)
        with lock:
            row.update(**update, seconds=round(time.monotonic() - start, 2))
            if row['status'] == 'pass' and name == 'test-integrations':
                report['versions']['modules'] = result['versions']
            print(row['status'], name, row['reason'] or '', flush=True)
            write(directory / 'report.json', report)

    jobs = concurrency(os.environ)
    if jobs == 1:
        for row in report['checks']:
            run(row)
        return

    rows = {row['name']: row for row in report['checks']}
    # Wait for check-all to release Starter's web/dist and the Vite cache
    # before client compatibility rebuilds assets, SSO runs, or API consumers use Vite.
    # Start long independent checks (upgrade matrix, coverage, integrations, first-login)
    # concurrently alongside check-all so they finish before Phase 2 begins.
    after_check_all = {'test-api-consumers', 'test-client-compatibility', 'test-sso', 'test-generated-components'}
    phase1 = [
        'check-all', 'test-upgrade-matrix', 'test-import-restart',
        'coverage-all', 'test-integrations', 'test-first-login',
        'coverage-root', 'check-api',
    ]
    phase2 = ['test-api-consumers', 'test-client-compatibility', 'test-sso', 'test-generated-components']
    pending = (
        [rows.pop(name) for name in phase1 if name in rows]
        + [rows.pop(name) for name in phase2 if name in rows]
        + list(rows.values())
    )
    max_workers = min(jobs, 3)
    in_flight = {}
    check_all_done = False
    with ThreadPoolExecutor(max_workers=max_workers) as pool:
        while pending or in_flight:
            while len(in_flight) < max_workers and pending:
                if check_all_done:
                    # Prioritize post-check-all checks as soon as the barrier opens.
                    candidate = next((row for row in pending if row['name'] in after_check_all), pending[0])
                else:
                    candidate = next((row for row in pending if row['name'] not in after_check_all), None)
                if candidate is None:
                    break
                pending.remove(candidate)
                in_flight[pool.submit(run, candidate)] = candidate['name']
            if not in_flight:
                break
            done_futs, _ = wait_futures(in_flight, return_when=FIRST_COMPLETED)
            for fut in done_futs:
                finished = in_flight.pop(fut)
                fut.result()
                if finished == 'check-all':
                    check_all_done = True


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--candidate-rc', default=None)
    args = parser.parse_args()
    os.chdir(ROOT)
    parent = Path(os.environ.get('FLINT_REPORT_DIR', tempfile.gettempdir())).resolve()
    require(parent != ROOT and ROOT not in parent.parents, 'Choose a report directory outside the checkout')
    parent.mkdir(parents=True, exist_ok=True)
    directory = Path(tempfile.mkdtemp(prefix='flint-release-', dir=parent))
    return run_release(directory, args.candidate_rc)


def run_release(directory, candidate_rc=None, *, starter_ready=False):
    ensure_unfiltered_node(os.environ)
    path = directory / 'report.json'
    print('Release report', path, flush=True)
    checks = []
    for name, (keys, env) in CHECKS.items():
        criteria = [item for key in keys.split() for item in (
            [key] if '.' in key else [f'{key}.{i}' for i in range(1, 5)])]
        checks.append(dict(name=name, command='make ' + name, criteria=criteria, environment=env,
                           status='unverified', reason='Not run', evidence=[]))
    report = dict(schemaVersion=1, starterReady=starter_ready, startedAt=datetime.now(timezone.utc).isoformat(), passed=False,
                  criteria=['B1.1', 'B1.2', 'B1.3', 'B1.4'],
                  releaseReady=False, checks=checks)
    try:
        initialize(report, candidate_rc=candidate_rc)
        write(path, report)
        run_checks(report, directory)
        verify_files(report, directory)
        unchanged(report)
        if report['tag'] == TARGET or os.environ.get('FLINT_RC_REPORT'):
            verify_rc(report)
        report.update(passed=True, releaseReady=not report['pending'])
    except (Invalid, ReleasedSeries) as error:
        report['reason'] = str(error)
    except Exception as error:
        report['reason'] = 'Preflight or verification error: ' + type(error).__name__
    report['finishedAt'] = datetime.now(timezone.utc).isoformat()
    write(path, report)
    print(report.get('reason', 'Checks passed'), flush=True)
    return 0 if report['passed'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
