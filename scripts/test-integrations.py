"""B2. Install the optional Flint modules as independent Go consumers."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading

from fixture_env import fixture_environment
from release_policy import PINS, shared_dependencies
from release_candidate import (ReleasedSeries, local_source, prepare_candidate,
                               release_versions, select_candidate, tag, verify_published_refs)
from release_modules import ADAPTERS, ANALYTICS, CORE, DEPENDENCIES, UPLOADS, MODULES, pin_dependencies, verify_adapter


ROOT = Path(__file__).resolve().parents[1]
GO = os.environ.get('GO', 'go')


def output(cwd, env, *args):
    result = subprocess.run(args, cwd=cwd, env=env, text=True, capture_output=True)
    if result.returncode:
        # The JSON test stream may contain private fixture URLs or tokens.
        if '-json' in args and 'test' in args:
            for line in result.stdout.splitlines():
                event = json.loads(line)
                if event.get('Action') == 'fail' and event.get('Test'):
                    print('Failed test:', event['Test'], file=sys.stderr)
        print(result.stderr.strip(), file=sys.stderr)
        raise SystemExit(f"{cwd.name} failed to run {' '.join(args[:3])}")
    return result.stdout.strip()


def stage(work, env, commit, source, release):
    # A cache separate from pin generation supplies canonical checksum witnesses.
    local = local_source(env, source, work / 'stage')
    archives = {}

    def download(module, ref):
        item = json.loads(output(work, local, GO, 'mod', 'download', '-json', module + '@' + ref))
        archives[module, item['Version']] = item
        return item

    versions = {}
    for module in MODULES:
        ref = release[module] if release else commit
        item = download(module, ref)
        revision = item['Origin']['Hash']
        if (not release or module == CORE) and revision != commit:
            raise SystemExit(f'{module} did not resolve to HEAD')
        if release:
            expected = output(source, env, 'git', 'rev-parse', '--verify', 'refs/tags/' + tag(module, ref) + '^{commit}')
            if item['Version'] != ref or revision != expected:
                raise SystemExit(f'{module} did not resolve to the requested tag')
            if module != CORE:
                verify_adapter(source, env, commit, module, revision)
        versions[module] = item['Version']

    # A standalone install must work with the adapter's own dependency pins.
    # Joint consumers exercise the candidate core and candidate GoUploads.
    singles = {}
    for module in ADAPTERS:
        archive = archives[module, versions[module]]
        manifest = json.loads(output(work, local, GO, 'mod', 'edit', '-json', archive['GoMod']))
        pins = {dep['Path']: dep['Version'] for dep in manifest['Require'] if dep['Path'] in MODULES}
        if set(pins) != DEPENDENCIES[module]:
            raise SystemExit(f'Unexpected Flint dependencies in {module}')
        sums = (Path(archive['Dir']) / 'go.sum').read_text().splitlines()
        for path, version in pins.items():
            if release and versions[path] != version:
                raise SystemExit(f'{module} requires {path}@{version} outside the release set')
            if (path, version) not in archives:
                download(path, version)
            dependency = archives[path, version]
            for suffix, key in (('', 'Sum'), ('/go.mod', 'GoModSum')):
                prefix = f'{path} {version}{suffix} '
                if [line for line in sums if line.startswith(prefix)] != [prefix + dependency[key]]:
                    raise SystemExit(f'Incorrect or missing {key} for {path} in {module}')
        singles[module] = {module: versions[module], **pins}
    return versions, singles, archives


def prepare(app, env, commit, direct, archives, source, release):
    app.mkdir()
    if app.name == 'starter':
        archive = app.parent / 'starter.tar'
        # The rehearsal tests the exact generated Starter patch. In published
        # mode the core commit predates the dependency-only adapter commits.
        staged = source != ROOT
        tree = 'HEAD' if staged else commit
        output(source, env, 'git', 'archive', '--output=' + str(archive), tree + ':examples/starter')
        output(app, env, 'tar', '-xf', archive)
        for name in ('media_test.go', 'mcp_test.go'):
            fixture = subprocess.check_output(['git', 'show', commit + ':testdata/integrations/' + name],
                                              cwd=ROOT, env=env)
            (app / ('release_' + name)).write_bytes(fixture)
        if release:
            before = [(app / file).read_bytes() for file in ('go.mod', 'go.sum')]
            pin_dependencies(app, {path: archives[path, version] for path, version in direct.items()})
            if staged and before != [(app / file).read_bytes() for file in ('go.mod', 'go.sum')]:
                raise SystemExit('Staged Starter pins are missing or inconsistent')
        manifest = json.loads(output(app, env, GO, 'mod', 'edit', '-json'))
        for replacement in manifest.get('Replace') or []:
            old = replacement['Old']
            spec = old['Path'] + ('@' + old['Version'] if old.get('Version') else '')
            output(app, env, GO, 'mod', 'edit', '-dropreplace=' + spec)
    else:
        output(app, env, GO, 'mod', 'init', 'example.test/' + app.name)
        imports = ''.join(f'import _ "{path}"\n' for path in direct)
        (app / 'main.go').write_text(f'package main\n{imports}\nfunc main() {{}}\n')
    output(app, env, GO, 'mod', 'edit', *(f'-require={path}@{v}' for path, v in direct.items()))
    # Keep audited transitive checksums. Flint itself comes from the selected
    # archives with independent checksums verified after resolution.
    files = [app / 'go.sum', *(Path(archives[item]['Dir']) / 'go.sum' for item in direct.items())]
    checksums = {line for file in files if file.exists() for line in file.read_text().splitlines()
                 if not line.startswith(CORE)}
    if release and app.name == 'starter':
        checksums.update(line for line in (app / 'go.sum').read_text().splitlines()
                         if line.partition(' ')[0] in MODULES)
    (app / 'go.sum').write_text('\n'.join(sorted(checksums)) + '\n')


def install(app, env, expected, archives):
    output(app, env, GO, 'mod', 'tidy')
    output(app, env, GO, 'mod', 'verify')
    if json.loads(output(app, env, GO, 'mod', 'edit', '-json')).get('Replace'):
        raise SystemExit(f'{app.name} still contains replace directives')
    fields = '{{.Path}}|{{.Version}}|{{.Sum}}|{{.GoModSum}}|{{if .Replace}}replaced{{end}}'
    graph = output(app, env, GO, 'list', '-mod=readonly', '-m', '-f', fields, 'all')
    selected, shared = {}, {}
    tracked = set().union(*PINS['dependencies'].values(), {'go.laravel.com'})
    for line in graph.splitlines():
        path, version, checksum, modsum, replacement = line.split('|')
        if replacement:
            raise SystemExit(f'{app.name} uses a replacement for {path}')
        if path in tracked:
            shared[path] = version
        if path in MODULES:
            if expected.get(path) != version:
                raise SystemExit(f'{app.name} selected unexpected {path}@{version}')
            witness = archives[path, version]
            if checksum != witness['Sum'] or modsum != witness['GoModSum']:
                raise SystemExit(f'{app.name} received different bytes for {path}@{version}')
            selected[path] = version
    if selected != expected:
        raise SystemExit(f'{app.name} is missing a required module')
    output(app, env, GO, 'build', '-mod=readonly', '-o', 'host', '.')
    if shared != shared_dependencies(selected):
        raise SystemExit(f'{app.name} selected unexpected shared dependencies: {shared}')
    return selected, shared


def exercise(app, env, package, tests, subtest=None):
    names = {test.split('/')[0] for test in tests}
    pattern = '^(' + '|'.join(sorted(names)) + ')$'
    if subtest:
        pattern += '/^' + re.escape(subtest) + '$'
    events = output(app, env, GO, 'test', '-mod=readonly', '-json', '-count=1', '-run', pattern, package)
    passed = set()
    for line in events.splitlines():
        event = json.loads(line)
        if event['Action'] == 'skip':
            raise SystemExit(f'{app.name} skipped a required test')
        if event['Action'] == 'pass':
            passed.add(event.get('Test'))
    if not set(tests).issubset(passed):
        raise SystemExit(f'{app.name} did not run every required test')


def check(work, report, source=ROOT, release=None):
    env = fixture_environment()
    env.update(GOWORK='off', GONOPROXY='none', GOFLAGS='-modcacherw -trimpath', GOTOOLCHAIN='local',
               FLINT_UI_DIST=str(ROOT / 'ui/dist'))
    published = report['mode'] == 'published'
    if published:
        release = release_versions(os.environ)
    versions, singles, archives = stage(work, env, report['commit'], source, release)
    report['adapterCommits'] = {module: archives[module, version]['Origin']['Hash']
                                for module, version in versions.items() if module != CORE}
    report['sums'] = {module: {key: archives[module, version][key] for key in ('Sum', 'GoModSum')}
                      for module, version in versions.items()}
    report['versions'] = versions
    if published:
        expected_refs = {CORE: report['commit'], **report['adapterCommits']}
        verify_published_refs(work, env, versions, expected_refs)
        env.update(GOPROXY='https://proxy.golang.org,direct', GOENV='off', GOSUMDB='sum.golang.org',
                   GONOSUMDB='none', GOPRIVATE='', GIT_ALLOW_PROTOCOL='https',
                   GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull)
    else:
        proxy = (work / 'stage/cache/download').as_uri()
        cache = (Path(output(work, env, GO, 'env', 'GOMODCACHE')) / 'cache/download').as_uri()
        env.update(GOPROXY=f"{proxy},{cache}," + env.get('GOPROXY', 'https://proxy.golang.org'),
                   GONOSUMDB=CORE)

    cases = [('starter', versions, versions), ('joint', versions, versions)]
    cases.extend((module.split('/')[-1], {module: versions[module]}, pins) for module, pins in singles.items())
    cases.append(('core', {CORE: versions[CORE]}, {CORE: versions[CORE]}))
    # Keep analytics early in parallel execution because it exercises Go tests.
    cases.sort(key=lambda item: (0 if item[0] in ('starter', 'joint', 'analytics') else 1, item[0]))

    serial = os.environ.get('FLINT_TEST_SERIAL') == '1'
    lock = threading.Lock()

    def run_case_item(item):
        name, direct, expected = item
        with lock:
            print('Checking', name, flush=True)
        app = work / name
        cache_name = name if published else 'shared'
        case = dict(env, GOMODCACHE=str(work / ('cache-' + cache_name)), GOPATH=str(work / ('go-' + cache_name)))
        prepare(app, case, report['commit'], direct, archives, source, release)
        selected, shared = install(app, case, expected, archives)
        checks = []
        if name == 'analytics':
            exercise(app, case, ANALYTICS, ['TestReportLifecycle', 'TestServiceAccounts', 'TestConsent', 'TestSiteAccess',
                                           'TestRefreshDisconnect', 'TestSearchIndependent'])
        if name == 'joint':
            upload = 'TestModuleResumesExternalResourceAndFinalizesAfterLastPatch'
            exercise(app, case, UPLOADS, [upload, upload + '/other-editor', upload + '/other-namespace'])
            checks.append({'criteria': ['B2.2'], 'status': 'pass'})
        if name == 'starter':
            result = {'criteria': ['B2.1'], 'status': 'pass' if published else 'unverified', 'published': published}
            if not published:
                result['reason'] = 'Local install only. External release tags are required.'
            checks.append(result)
            starter_runs = [
                ('.', ['TestReleaseMediaResizer/react', 'TestReleaseMediaResizer/vue'], None),
                (CORE + '/e2etest', ['TestRemoteMCPGrant/sqlite'], 'sqlite'),
                ('.', ['TestStarterRemoteMCP/remote', 'TestStarterRemoteMCP/both',
                       'TestReleaseMCPDisabled/react', 'TestReleaseMCPDisabled/vue'], None),
            ]
            if serial:
                for pkg, tests, subtest in starter_runs:
                    exercise(app, case, pkg, tests, subtest=subtest)
            else:
                with ThreadPoolExecutor(max_workers=len(starter_runs)) as subpool:
                    futs = [subpool.submit(exercise, app, case, pkg, tests, subtest) for pkg, tests, subtest in starter_runs]
                    for fut in futs:
                        fut.result()
            checks.append({'criteria': ['B2.3'], 'status': 'pass', 'processor': 'loopback'})
            checks.append({'criteria': ['B2.4'], 'status': 'pass', 'issuer': 'loopback'})
        with lock:
            report.setdefault('dependencies', {})[name] = shared
            report['consumers'][name] = selected
            report['checks'].extend(checks)
            print('Selected', selected, flush=True)

    if serial:
        for item in cases:
            run_case_item(item)
    elif published:
        with ThreadPoolExecutor(max_workers=4) as pool:
            futs = [pool.submit(run_case_item, item) for item in cases]
            for fut in futs:
                fut.result()
    else:
        # Warm the shared module cache once with the largest consumer (starter)
        # so the remaining 10 consumers reuse unpacked third-party modules in parallel.
        warm = next(item for item in cases if item[0] == 'starter')
        rest = [item for item in cases if item[0] != 'starter']
        run_case_item(warm)
        with ThreadPoolExecutor(max_workers=4) as pool:
            futs = [pool.submit(run_case_item, item) for item in rest]
            for fut in futs:
                fut.result()
    report['checks'].sort(key=lambda row: row['criteria'])
    if published:
        verify_published_refs(work, env, versions, expected_refs)
        for path, version in versions.items():
            ref = 'refs/tags/' + tag(path, version) + '^{commit}'
            if output(ROOT, env, 'git', 'rev-parse', '--verify', ref) != expected_refs[path]:
                raise SystemExit('Release tags changed during integration checks')


def run(mode, commit, candidate=None):
    report = {'schemaVersion': 1, 'mode': mode, 'commit': commit, 'status': 'fail',
              'versions': {}, 'consumers': {}, 'checks': [], 'rehearsal': candidate is not None}
    patches = {}
    with tempfile.TemporaryDirectory(prefix='flint-integrations-') as folder:
        work = Path(folder)
        if candidate:
            env = dict(fixture_environment(), GOFLAGS='-modcacherw -trimpath', GOTOOLCHAIN='local')
            source, patches = prepare_candidate(work, env, ROOT, commit, GO, candidate)
            check(work, report, source, candidate)
            report['patches'] = {name: hashlib.sha256(text.encode()).hexdigest() for name, text in patches.items()}
        else:
            check(work, report)
    report['status'] = 'pass'
    return report, patches


def local_versions(commit, candidate_rc):
    if not os.environ.get('FLINT_RC_REPORT'):
        return select_candidate(output(ROOT, None, 'git', 'tag', '--list').splitlines(), candidate_rc)
    # A standalone invocation must enforce the same RC evidence, ancestry,
    # artifact and tag checks as the parent gate. An environment flag alone
    # cannot authorize a stable rehearsal.
    from release_check import Invalid, initialize
    verified = {'checks': []}
    try:
        initialize(verified, candidate_rc)
    except Invalid as error:
        raise SystemExit(str(error)) from error
    if verified['commit'] != commit or not verified['promotion'] or verified['mode'] != 'local':
        raise SystemExit('Expected a verified local promotion at HEAD')
    return verified['rehearsalVersions']


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--rehearse-rc', action='store_true')
    parser.add_argument('--candidate-rc', default=os.getenv('FLINT_CANDIDATE_RC') or None)
    args = parser.parse_args()
    candidate_rc = args.candidate_rc or None
    mode = os.environ.get('FLINT_RELEASE_MODE', 'local')
    if mode not in ('local', 'published') or ((args.rehearse_rc or candidate_rc is not None) and mode != 'local'):
        raise SystemExit('Expected local mode for a rehearsal or published mode for external checks')
    commit = output(ROOT, None, 'git', 'rev-parse', 'HEAD')
    directory = os.environ.get('FLINT_REPORT_DIR')
    if args.rehearse_rc and not directory:
        directory = tempfile.mkdtemp(prefix='flint-rehearsal-')
    if directory and mode == 'local' and (Path(directory) / 'candidate').exists():
        raise SystemExit('Use a fresh FLINT_REPORT_DIR to avoid mixing rehearsal results')
    result = {'schemaVersion': 1, 'mode': mode, 'commit': commit, 'status': 'fail'}
    filename = 'rehearsal.json' if args.rehearse_rc else 'integrations.json'
    try:
        serial = os.environ.get('FLINT_TEST_SERIAL') == '1'
        if mode == 'local':
            versions = local_versions(commit, candidate_rc)
            print('Rehearsing', versions[CORE], 'with isolated tags', flush=True)
        if not args.rehearse_rc and mode == 'local' and not serial:
            with ThreadPoolExecutor(max_workers=2) as pool:
                local_fut = pool.submit(run, mode, commit)
                rc_fut = pool.submit(run, mode, commit, versions)
                result, _ = local_fut.result()
                candidate, patches = rc_fut.result()
        else:
            if not args.rehearse_rc:
                result, _ = run(mode, commit)
            if mode == 'local':
                candidate, patches = run(mode, commit, versions)
        if mode == 'local':
            if local_versions(commit, candidate_rc) != versions:
                raise SystemExit('Release tags changed during the rehearsal')
            if args.rehearse_rc:
                result = candidate
            else:
                result['candidate'] = candidate
        if output(ROOT, None, 'git', 'rev-parse', 'HEAD') != commit:
            raise SystemExit('HEAD changed during integration checks')
        if directory and mode == 'local':
            target = Path(directory) / 'candidate'
            target.mkdir(parents=True)
            for name, text in patches.items():
                (target / name).write_text(text)
    except BaseException:
        result['status'] = 'fail'
        raise
    finally:
        if directory:
            Path(directory).mkdir(parents=True, exist_ok=True)
            (Path(directory) / filename).write_text(json.dumps(result, indent=2, sort_keys=True) + '\n')
            print('Report', Path(directory) / filename)
    print(f'Integration checks passed ({mode})')


if __name__ == '__main__':
    try:
        main()
    except (ReleasedSeries, ValueError) as error:
        raise SystemExit(str(error)) from error
