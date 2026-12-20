"""Run an exact-tree release rehearsal without publishing or using application data."""
from concurrent.futures import ThreadPoolExecutor
from contextlib import nullcontext
from datetime import datetime, timezone
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import subprocess
import tempfile
import threading
import time

from fixture_env import fixture_environment
from release_candidate import next_candidate
from release_evidence import CLIENTS, MODULE, PACKAGE_BASE, Invalid, require, sdk_archives, validate
from release_fixtures import databases

ROOT = Path(__file__).resolve().parents[1]
BASELINE = '67f059812fed4ba8ff5fe4c2297b46d6592c59cc'
TAG = r'v1\.0\.0(?:-rc\.[1-9]\d*)?'
ADAPTERS = {f'FLINT_{name.upper()}_VERSION': MODULE + '/integrations/' + name
            for name in ('gouploads', 'mcp', 'mediaresizer')}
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
    'test-first-login': ('A1 B1.3', 'Laravel Go 0.4.0, PostgreSQL 17, ' + UI),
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
        for path in (f'ui/sdk/flint-{client}.tgz', f'ui/sdk/flint-{client}-components.tgz',
                     f'ui/dist/{client}/flint-manifest.json',
                     f'ui/scaffold/{client}/package-lock.json'):
            data = Path(path).read_bytes()
            require(data == subprocess.check_output(['git', 'show', head + ':' + path], stderr=subprocess.PIPE),
                    'Artifact differs from the selected commit')
            hashes[path] = hashlib.sha256(data).hexdigest()
    return hashes


def versions():
    go = output(os.environ.get('GO', 'go'), 'version').split()[2]
    laravel = output(os.environ.get('GO', 'go'), 'list', '-mod=readonly', '-m', '-f', '{{.Version}}', 'go.laravel.com')
    require(go == 'go1.27.5' and laravel == 'v0.4.0', 'Wrong Go or Laravel Go version')
    node, npm = output('node', '--version'), output(os.environ.get('NPM', 'npm'), '--version')
    require(re.fullmatch(r'v24\.\d+\.\d+', node) and re.fullmatch(r'\d+\.\d+\.\d+', npm), 'Check Node 24 and npm')
    for client in CLIENTS:
        manifest = json.loads(Path(f'ui/dist/{client}/flint-manifest.json').read_text())
        require(manifest['client'] == client and manifest['sdkVersion'] == '0.2.0' and manifest['contract'] == 9,
                'Unexpected client, SDK or protocol')
    tools = dict(go=go, laravel=laravel, node=node, npm=npm, sdk='0.2.0', contract=9, python=platform.python_version())
    for package in ('react', 'vue', 'typescript', 'vite', '@playwright/test'):
        root = 'examples/starter/web' if package == '@playwright/test' else 'ui'
        version = json.loads(Path(root, 'node_modules', package, 'package.json').read_text())['version']
        require(re.fullmatch(r'\d+\.\d+\.\d+', version), 'Unexpected client dependency')
        tools[package] = version
    return tools


def comparison(head, tag, preflight=False):
    """Only a documentation-only promotion of the latest RC is eligible."""
    if tag:
        require(re.fullmatch(TAG, tag), 'Invalid release tag')
        try:
            tagged = git('rev-parse', '--verify', 'refs/tags/' + tag + '^{commit}')
        except subprocess.CalledProcessError as error:
            raise Invalid('Missing core release tag. Fetch the published tags first.') from error
        require(tagged == head, 'Core release tag does not match HEAD')
    if tag == 'v1.0.0' or preflight:
        labels = git('tag', '--list', 'v1.0.0-rc.*').splitlines()
        candidates = [v for v in labels if re.fullmatch(TAG, v)]
        require(candidates, 'Stable requires a verified RC')
        previous = max(candidates, key=lambda s: int(s.split('.')[-1]))
        base = git('rev-parse', 'refs/tags/' + previous + '^{commit}')
        git('merge-base', '--is-ancestor', base, head)
        changes = git('diff', '--name-only', '--no-renames', '-z', base, head).strip('\0').split('\0')
        require(all(path in ('', 'README.md', 'CHANGELOG.md', 'SECURITY.md') or
                    re.fullmatch(r'docs/[^/]+\.md', path) for path in changes),
                'Executable or migration changes since RC require a new RC')
        return base, previous
    tags = git('tag', '--merged', head + '^', '--sort=-version:refname').splitlines()
    previous = next((v for v in tags if v != tag and re.fullmatch(TAG, v)), None)
    base = git('rev-parse', 'refs/tags/' + previous + '^{commit}') if previous else BASELINE
    git('merge-base', '--is-ancestor', base, head)
    return base, previous


def comparison_for(report):
    # In local preflight HEAD itself may be the last RC. In ordinary RC runs
    # the compatibility reference is the preceding tag, never the RC itself.
    return comparison(report['commit'], report['tag'], preflight=report.get('promotion', False))


def adapter_commits(tag, requested):
    require(isinstance(requested, dict) and requested.keys() == ADAPTERS.keys()
            and all(isinstance(v, str) and re.fullmatch(r'v[01]\.\d+\.\d+(?:-rc\.[1-9]\d*)?', v)
                    for v in requested.values()), 'Published checks require three explicit adapter versions')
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


def initialize(report):
    report.update(identity())
    require(not report['dirty'], 'Dirty checkout')
    mode = os.environ.get('FLINT_RELEASE_MODE', 'local')
    tag = os.environ.get('FLINT_RELEASE') or None
    require((mode == 'local' and not tag) or (mode == 'published' and tag and re.fullmatch(TAG, tag)),
            'Expected local without tag or published with exact version')
    promotion = bool(os.environ.get('FLINT_RC_REPORT'))
    require(not promotion or mode == 'local' or tag == 'v1.0.0', 'RC evidence applies only to stable promotion')
    report.update(mode=mode, tag=tag, promotion=promotion)
    report['base'], report['baseTag'] = comparison_for(report)
    report['packageBase'] = report['base'] if report['baseTag'] else PACKAGE_BASE
    if mode == 'published':
        requested = {key: os.getenv(key, '') for key in ADAPTERS}
        report['adapterCommits'] = adapter_commits(tag, requested)
        report['requestedAdapters'] = requested
    report['pending'] = []
    if mode == 'local':
        report['rehearsalVersions'] = next_candidate(git('tag', '--list').splitlines())
        report['pending'].append(dict(criteria=['B2.1'], reason='Local archives only. Repeat on published tags.'))
    if tag != 'v1.0.0':
        report['pending'].append(dict(criteria=['B1.4'], reason='Compare the stable candidate with the verified RC.'))
    if tag == 'v1.0.0' or os.environ.get('FLINT_RC_REPORT'):
        verify_rc(report)
    report['artifacts'] = artifacts(report['commit'])
    report['versions'] = versions()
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
            row['command'] += f" FLINT_TEST_UPGRADE_FROM={report['base']} FLINT_TEST_UPGRADE_TO={report['commit']}"


def unchanged(report):
    actual = identity()
    require(actual == {key: report[key] for key in actual} and not actual['dirty'], 'Checkout changed')
    require(artifacts(actual['commit']) == report['artifacts'], 'Artifact checksum changed')
    require(comparison_for(report) == (report['base'], report['baseTag']), 'Revision changed')
    if report['mode'] == 'published':
        verify_adapter_tags(report)
    else:
        require(next_candidate(git('tag', '--list').splitlines()) == report['rehearsalVersions'],
                'Proposed RC versions changed during the checks')


def verify_files(report, directory):
    rows = report['checks']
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
        if row['name'] in ('check-api', 'test-api-consumers'):
            sdk_archives(result, report, row['name'] == 'test-api-consumers')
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
    require(label and '-rc.' in label and rc['mode'] == 'published' and rc['tag'] == label
            and rc['passed'] is True and rc['dirty'] is False and rc['commit'] == base
            and rc['tree'] == git('rev-parse', base + '^{tree}'), 'Wrong RC report')
    verify_adapter_tags(rc)
    verify_files(rc, path.parent)
    require(rc.get('artifacts') == artifacts(base), 'RC archives changed since verification')


def write(path, data):
    tmp = path.with_suffix('.tmp')
    tmp.write_text(json.dumps(data, indent=2, ensure_ascii=False) + '\n')
    tmp.replace(path)


def environment(report, work):
    env = fixture_environment('GO', 'NPM', 'GOLANGCI_LINT', 'FLINT_FIRST_LOGIN_TEMPLATE')
    for key in ('CACHE_STORE', 'FILESYSTEM_DISK', 'MAIL_MAILER', 'QUEUE_CONNECTION', 'GOFLAGS',
                'CI', 'PLAYWRIGHT_REPORTER', 'PLAYWRIGHT_JSON_OUTPUT_NAME', 'PLAYWRIGHT_JSON_OUTPUT_FILE'):
        env.pop(key, None)
    env.update(FLINT_REPORT_DIR=str(work), FLINT_API_BASE=report['base'], FLINT_API_CATALOG_BASE=report['base'],
               FLINT_API_COMPONENT_BASE=report['packageBase'],
               FLINT_TEST_UPGRADE_FROM=report['base'], FLINT_TEST_UPGRADE_TO=report['commit'],
               FLINT_RELEASE_MODE=report['mode'], GOTOOLCHAIN='local', GOENV='off', NO_COLOR='1')
    if report['mode'] == 'published':
        env.update(report['requestedAdapters'], FLINT_RELEASE=report['tag'])
    return env


def command_failure(code, log):
    # Expose a known failed target, never arbitrary command output or URLs.
    targets = {'test-integration-db', 'vet', 'fmt-check', 'lint', 'test-ui', 'ui-check-generated',
               'test-datagrid', 'test-panel-request', 'test-components', 'test-accessibility',
               'test-browser-minimal', 'test-consumer', 'test-backoffice', 'check-common'}
    for line in log:
        failure = re.fullmatch(r'make(?:\[\d+\])?: \*\*\* \[(?:Makefile:\d+: )?([a-z-]+)\] Error \d+', line.strip())
        if failure and failure[1] in targets:
            return f"Command failed (exit {code}) in {failure[1]}"
    return f"Command failed (exit {code})"


def execute(name, report):
    unchanged(report)
    with tempfile.TemporaryDirectory() as scratch:
        work = Path(scratch)
        env = environment(report, work)
        with databases() if name in ('check-all', 'coverage-all') else nullcontext({}) as fixtures:
            log = []
            with subprocess.Popen(['make', name], env={**env, **fixtures}, text=True, errors='replace',
                                  stdout=subprocess.PIPE, stderr=subprocess.STDOUT) as proc:
                for line in proc.stdout:
                    log.append(line)
                    # Only known milestones go to the terminal. Test logs can contain private URLs.
                    if re.fullmatch(r'(?:Running \d+ tests? using \d+ workers?|Testing [./\w-]+|'
                                    r'Checking (?:core|gouploads|mediaresizer|mcp|joint|starter)|'
                                    r'--- FAIL: Test\w+ \([\d.s]+\)|\s*\d+ passed \([.\dms]+\)|'
                                    r'ℹ pass \d+|0 issues\.)', line.rstrip()):
                        print(name, line.strip(), flush=True)
            if proc.returncode:
                raise Invalid(command_failure(proc.returncode, log))
        result = validate(name, ''.join(log), work, report)
    unchanged(report)
    return result


def run_checks(report, directory):
    # Only coverage and other non-browser commands can overlap the main suite.
    lock = threading.Lock()

    def run(row):
        name = row['name']
        print('Starting', name, flush=True)
        start = time.monotonic()
        try:
            result = execute(name, report)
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

    rows = {row['name']: row for row in report['checks']}
    with ThreadPoolExecutor(max_workers=1) as pool:
        suite = pool.submit(run, rows.pop('check-all'))
        for name in ('test-import-restart', 'coverage-root', 'coverage-all', 'check-api', 'test-integrations'):
            run(rows.pop(name))
        suite.result()
    for row in rows.values():
        run(row)


def main():
    os.chdir(ROOT)
    parent = Path(os.environ.get('FLINT_REPORT_DIR', tempfile.gettempdir())).resolve()
    require(parent != ROOT and ROOT not in parent.parents, 'Choose a report directory outside the checkout')
    parent.mkdir(parents=True, exist_ok=True)
    directory = Path(tempfile.mkdtemp(prefix='flint-release-', dir=parent))
    path = directory / 'report.json'
    print('Release report', path, flush=True)
    checks = []
    for name, (keys, env) in CHECKS.items():
        criteria = [item for key in keys.split() for item in (
            [key] if '.' in key else [f'{key}.{i}' for i in range(1, 5)])]
        checks.append(dict(name=name, command='make ' + name, criteria=criteria, environment=env,
                           status='unverified', reason='Not run', evidence=[]))
    report = dict(schemaVersion=1, startedAt=datetime.now(timezone.utc).isoformat(), passed=False,
                  criteria=['B1.1', 'B1.2', 'B1.3', 'B1.4'],
                  releaseReady=False, checks=checks)
    try:
        initialize(report)
        write(path, report)
        run_checks(report, directory)
        verify_files(report, directory)
        unchanged(report)
        if report['tag'] == 'v1.0.0' or os.environ.get('FLINT_RC_REPORT'):
            verify_rc(report)
        report.update(passed=True, releaseReady=not report['pending'])
    except Invalid as error:
        report['reason'] = str(error)
    except Exception as error:
        report['reason'] = 'Preflight or verification error: ' + type(error).__name__
    report['finishedAt'] = datetime.now(timezone.utc).isoformat()
    write(path, report)
    print(report.get('reason', 'Checks passed'), flush=True)
    return 0 if report['passed'] else 1


if __name__ == '__main__':
    raise SystemExit(main())
