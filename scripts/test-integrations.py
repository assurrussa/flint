"""B2. Install the optional Flint modules as independent Go consumers."""
import json
import os
from pathlib import Path
import re
import shutil
import subprocess
import sys
import tempfile

from fixture_env import fixture_environment


ROOT = Path(__file__).resolve().parents[1]
GO = os.environ.get('GO', 'go')
CORE = 'github.com/assurrussa/flint'
UPLOADS, MCP, MEDIA = (f'{CORE}/integrations/{name}' for name in ('gouploads', 'mcp', 'mediaresizer'))
MODULES = {CORE: 'FLINT_RELEASE', UPLOADS: 'FLINT_GOUPLOADS_VERSION',
           MCP: 'FLINT_MCP_VERSION', MEDIA: 'FLINT_MEDIARESIZER_VERSION'}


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


def verify_adapter(env, commit, module, revision):
    # An adapter can be tagged later to record final dependency checksums.
    # Its implementation and tests must still be the ones reviewed with core.
    folder = module[len(CORE) + 1:]
    changed = output(ROOT, env, 'git', 'diff', '--no-renames', '--name-only', commit, revision, '--', folder)
    if not changed:
        return
    metadata = {folder + '/go.mod', folder + '/go.sum'}
    if not set(changed.splitlines()) <= metadata:
        raise SystemExit(f'{module} sources differ from the release commit')
    output(ROOT, env, 'git', 'merge-base', '--is-ancestor', commit, revision)


def stage(work, env, commit, published):
    # Ask Go for canonical module zips, including nested-module exclusions.
    # Published runs use these as checksum witnesses only.
    local = dict(env, GOPROXY='direct', GOMODCACHE=str(work / 'stage'), GONOSUMDB=CORE,
                 GIT_ALLOW_PROTOCOL='file', GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
                 GIT_CONFIG_COUNT='1', GIT_CONFIG_KEY_0=f'url.{ROOT.as_uri()}.insteadOf',
                 GIT_CONFIG_VALUE_0='https://' + CORE)
    archives = {}

    def download(module, ref):
        item = json.loads(output(work, local, GO, 'mod', 'download', '-json', module + '@' + ref))
        archives[module, item['Version']] = item
        return item

    versions = {}
    if published:
        for variable in MODULES.values():
            if not re.fullmatch(r'v(?:0|1)\.\d+\.\d+(?:-rc\.[1-9]\d*)?', os.environ.get(variable, '')):
                raise SystemExit(f'Supply an exact release tag in {variable}')
    for module, variable in MODULES.items():
        ref = os.environ.get(variable, '') if published else commit
        item = download(module, ref)
        if (not published or module == CORE) and item['Origin']['Hash'] != commit:
            raise SystemExit(f'{module} did not resolve to HEAD')
        if published and item['Version'] != ref:
            raise SystemExit(f'{module} did not resolve to the requested tag')
        if published and module != CORE:
            verify_adapter(local, commit, module, item['Origin']['Hash'])
        versions[module] = item['Version']

    # A standalone install must work with the adapter's own dependency pins.
    # Joint consumers exercise the candidate core and candidate GoUploads.
    singles = {}
    for module in (UPLOADS, MCP, MEDIA):
        archive = archives[module, versions[module]]
        manifest = json.loads(output(work, local, GO, 'mod', 'edit', '-json', archive['GoMod']))
        pins = {dep['Path']: dep['Version'] for dep in manifest['Require'] if dep['Path'] in MODULES}
        if set(pins) != ({CORE, UPLOADS} if module == MEDIA else {CORE}):
            raise SystemExit(f'Unexpected Flint dependencies in {module}')
        sums = (Path(archive['Dir']) / 'go.sum').read_text().splitlines()
        for path, version in pins.items():
            if published and versions[path] != version:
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


def prepare(app, env, commit, direct, archives):
    app.mkdir()
    if app.name == 'starter':
        archive = app.parent / 'starter.tar'
        output(ROOT, env, 'git', 'archive', '--output=' + str(archive), commit + ':examples/starter')
        output(app, env, 'tar', '-xf', archive)
        for fixture in (ROOT / 'testdata/integrations').glob('*_test.go'):
            shutil.copyfile(fixture, app / ('release_' + fixture.name))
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
    (app / 'go.sum').write_text('\n'.join(sorted(checksums)) + '\n')


def install(app, env, expected, archives):
    output(app, env, GO, 'mod', 'tidy')
    output(app, env, GO, 'mod', 'verify')
    if json.loads(output(app, env, GO, 'mod', 'edit', '-json')).get('Replace'):
        raise SystemExit(f'{app.name} still contains replace directives')
    fields = '{{.Path}}|{{.Version}}|{{.Sum}}|{{.GoModSum}}|{{if .Replace}}replaced{{end}}'
    graph = output(app, env, GO, 'list', '-mod=readonly', '-m', '-f', fields, 'all')
    selected = {}
    for line in graph.splitlines():
        path, version, checksum, modsum, replacement = line.split('|')
        if replacement:
            raise SystemExit(f'{app.name} uses a replacement for {path}')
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
    return selected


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


def check(work, report):
    env = fixture_environment()
    env.update(GOWORK='off', GONOPROXY='none', GOFLAGS='-modcacherw -trimpath', GOTOOLCHAIN='local')
    published = report['mode'] == 'published'
    versions, singles, archives = stage(work, env, report['commit'], published)
    report['versions'] = versions
    if published:
        env.update(GOPROXY='https://proxy.golang.org,direct', GOENV='off', GOSUMDB='sum.golang.org',
                   GONOSUMDB='none', GOPRIVATE='', GIT_ALLOW_PROTOCOL='https',
                   GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull)
    else:
        proxy = (work / 'stage/cache/download').as_uri()
        cache = (Path(output(work, env, GO, 'env', 'GOMODCACHE')) / 'cache/download').as_uri()
        env.update(GOPROXY=f"{proxy},{cache}," + env.get('GOPROXY', 'https://proxy.golang.org'),
                   GONOSUMDB=CORE)

    cases = [('core', {CORE: versions[CORE]}, {CORE: versions[CORE]})]
    cases.extend((module.split('/')[-1], {module: versions[module]}, pins) for module, pins in singles.items())
    cases.extend((name, versions, versions) for name in ('joint', 'starter'))
    for name, direct, expected in cases:
        print('Checking', name, flush=True)
        app = work / name
        cache_name = name if published else 'local'
        case = dict(env, GOMODCACHE=str(work / ('cache-' + cache_name)), GOPATH=str(work / ('go-' + cache_name)))
        prepare(app, case, report['commit'], direct, archives)
        selected = install(app, case, expected, archives)
        report['consumers'][name] = selected
        print('Selected', selected, flush=True)
        if name == 'joint':
            upload = 'TestModuleResumesExternalResourceAndFinalizesAfterLastPatch'
            exercise(app, case, UPLOADS, [upload, upload + '/other-editor', upload + '/other-namespace'])
            report['checks'].append({'criteria': ['B2.2'], 'status': 'pass'})
        if name == 'starter':
            report['checks'].append({'criteria': ['B2.1'], 'status': 'pass', 'published': published})
            exercise(app, case, '.', ['TestReleaseMediaResizer/react', 'TestReleaseMediaResizer/vue'])
            report['checks'].append({'criteria': ['B2.3'], 'status': 'pass', 'processor': 'loopback'})
            exercise(app, case, CORE, ['TestRemoteMCPGrant/sqlite'], subtest='sqlite')
            exercise(app, case, '.', ['TestStarterRemoteMCP/remote', 'TestStarterRemoteMCP/both',
                                       'TestReleaseMCPDisabled/react', 'TestReleaseMCPDisabled/vue'])
            report['checks'].append({'criteria': ['B2.4'], 'status': 'pass', 'issuer': 'loopback'})


def main():
    mode = os.environ.get('FLINT_RELEASE_MODE', 'local')
    if mode not in ('local', 'published'):
        raise SystemExit('FLINT_RELEASE_MODE must be local or published')
    commit = output(ROOT, None, 'git', 'rev-parse', 'HEAD')
    report = {'schemaVersion': 1, 'mode': mode, 'commit': commit, 'status': 'fail',
              'versions': {}, 'consumers': {}, 'checks': []}
    try:
        with tempfile.TemporaryDirectory(prefix='flint-integrations-') as folder:
            check(Path(folder), report)
        report['status'] = 'pass'
    finally:
        if os.environ.get('FLINT_REPORT_DIR'):
            directory = Path(os.environ['FLINT_REPORT_DIR'])
            directory.mkdir(parents=True, exist_ok=True)
            (directory / 'integrations.json').write_text(json.dumps(report, indent=2, sort_keys=True) + '\n')
    print(f'Integration checks passed ({mode})')


if __name__ == '__main__':
    main()
