"""Validate a local verification bundle. Only --publish contacts registries or reads Keychain."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import ssl
import subprocess
import sys
import tarfile
import tempfile
from urllib.error import HTTPError
from urllib.request import urlopen

from build_flint_assets import ROOT, assets_digest, build_assets_module
from release_candidate import PATCHES, prepare_candidate, select_candidate, tag
from release_evidence import ARCHIVES, Invalid, require, verify_patches
from release_modules import ADAPTERS, CORE, LOCKS, MEDIA, MODULES
from release_policy import PINS, SERIES, matches

REGISTRY = 'https://registry.npmjs.org/'
SOURCE = 'git@github.com:assurrussa/flint.git'
ASSETS = 'git@github.com:assurrussa/flint-assets.git'
# No host aliases, proxy commands, interactive prompts or writes to known_hosts.
SSH = ('/usr/bin/ssh -F /dev/null -o BatchMode=yes -o StrictHostKeyChecking=yes '
       '-o UpdateHostKeys=no -o PreferredAuthentications=publickey -o ConnectTimeout=15')
MAIN = 'refs/heads/main'
GROUPS = ((CORE, LOCKS), tuple(m for m in ADAPTERS if m not in (LOCKS, MEDIA)), (MEDIA,))
VERSION = re.compile(r'(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-rc\.([1-9][0-9]*))?')


def validate_selection(version, report, rehearsal):
    wanted = 'v' + version
    require(matches(CORE, wanted) and report['passed'] is True and report['mode'] == 'local'
            and report['dirty'] is False and report['pins'] == PINS and report['versions']['sdk'] == version,
            'Supply a passing local verification for the selected SDK version')
    if '-rc.' not in wanted:
        require(report.get('promotion') is True, 'Stable requires verified promotion evidence')
    versions = {path: stable + wanted.removeprefix(SERIES[CORE]) for path, stable in SERIES.items()}
    require(versions == report['rehearsalVersions'] == rehearsal['versions']
            and set(rehearsal['adapterCommits']) == set(ADAPTERS)
            and set(rehearsal['sums']) == set(MODULES), 'The rehearsed module set must match this release')
    return versions


def stage(work, report, version):
    """Publish immutable snapshots, even if someone rebuilds the clients later."""
    out = work / 'assets'
    build_assets_module(ROOT / 'ui/dist', out)
    require(assets_digest(out) == report['artifacts']['flint-assets/sha256'], 'Changed flint-assets contents')
    packages = {}
    for name, key in ARCHIVES.items():
        path = work / Path(key).name
        shutil.copyfile(ROOT / key, path)
        data = path.read_bytes()
        require(hashlib.sha256(data).hexdigest() == report['artifacts'][key], 'Changed SDK archive')
        with tarfile.open(path, 'r:gz') as archive:
            metadata = json.load(archive.extractfile('package/package.json'))
        require(metadata['name'] == name and metadata['version'] == version
                and metadata.get('publishConfig') == {'access': 'public'}, 'Unexpected npm publication identity')
        packages[name] = (path, 'sha512-' + base64.b64encode(hashlib.sha512(data).digest()).decode())
    return out, packages


def minimal_env():
    return {key: os.environ[key] for key in ('PATH', 'HOME', 'TMPDIR', 'LANG') if key in os.environ}


def run(directory, env, *args, action=None):
    # Never forward a credential helper's output or a registry error body.
    result = subprocess.run(args, cwd=directory, env=env, capture_output=True, text=True, timeout=180)
    if result.returncode and action in ('ls-remote', 'fetch', 'push'):
        detail = result.stderr.lower()
        if 'host key verification failed' in detail or 'host identification has changed' in detail:
            raise Invalid('Unknown or changed GitHub host key. Verify the fingerprint before retrying.')
        if 'publickey' in detail or 'agent refused' in detail or 'sign_and_send_pubkey' in detail:
            raise Invalid('GitHub SSH authentication failed. Check the SSH agent and available keys with ssh-add -l.')
        repo = 'flint-assets' if ASSETS in args else 'flint'
        raise Invalid(f'GitHub SSH {action} failed for {repo}. Check connectivity, repository access and write permissions.')
    if result.returncode and args[0] == '/usr/bin/security':
        raise Invalid('Cannot read npm token from Keychain. Check flint.npmjs.org and account assurrussa.')
    require(result.returncode == 0, 'Release command failed: ' + Path(args[0]).name + ' ' + (action or args[1]))
    return result.stdout.strip()


def git(directory, *args, identity=None):
    env = dict(minimal_env(), PATH='/usr/bin:/bin', GIT_CONFIG_GLOBAL=os.devnull,
               GIT_CONFIG_NOSYSTEM='1', GIT_TERMINAL_PROMPT='0', GIT_ALLOW_PROTOCOL='ssh')
    command = ('/usr/bin/git', '-c', 'core.hooksPath=' + os.devnull, '-c', 'credential.helper=')
    if args[0] in ('ls-remote', 'fetch', 'push'):
        destination = next((a for a in args[1:] if not a.startswith('-')), None)
        require(destination in (SOURCE, ASSETS), 'Unexpected release repository')
        # Both repositories are disposable and have no configured remotes.
        # Reject local rewrites too, including pushInsteadOf and pushurl.
        names = run(directory, env, *command, 'config', '--includes', '--name-only', '--list', action='config')
        require(not any(key.lower().startswith(('url.', 'remote.', 'core.sshcommand'))
                        for key in names.splitlines()), 'Unexpected Git transport configuration')
        env = dict(env, GIT_SSH_COMMAND=SSH, GIT_SSH_VARIANT='ssh', LC_ALL='C')
        if os.environ.get('SSH_AUTH_SOCK'):
            env['SSH_AUTH_SOCK'] = os.environ['SSH_AUTH_SOCK']
    elif identity:
        env.update(identity)
    return run(directory, env, *command, *args, action=args[0])


def refs(directory, url):
    lines = git(directory, 'ls-remote', '--refs', url)
    return {ref: oid for oid, ref in (line.split('\t') for line in lines.splitlines())}


def missing(existing, desired):
    for ref, oid in desired.items():
        require(ref not in existing or existing[ref] == oid, 'Conflicting remote ref: ' + ref)
    return {ref: oid for ref, oid in desired.items() if ref not in existing}


def reject_newer_tags(remote, module, version):
    prefix = 'refs/tags/' + tag(module, 'v')
    wanted = sdk_order(version.removeprefix('v'))
    for ref in remote:
        if ref.startswith(prefix) and VERSION.fullmatch(current := ref[len(prefix):]):
            require(sdk_order(current) <= wanted, 'A newer remote release already exists: ' + ref)


def verify_remote_rc(existing, rc):
    require(rc and rc['mode'] == 'published' and rc['passed'] is True
            and rc['versions']['modules'].keys() == MODULES.keys()
            and rc['adapterCommits'].keys() == set(ADAPTERS), 'Expected a verified published RC set')
    commits = {CORE: rc['commit'], **rc['adapterCommits']}
    for module, version in rc['versions']['modules'].items():
        require(matches(module, version) and '-rc.' in version and (module != CORE or version == rc['tag']),
                'Invalid published RC version for ' + module)
        reject_newer_tags(existing, module, version)
        ref = 'refs/tags/' + tag(module, version)
        # Preserve exact tag identity, including the object ID of annotated tags.
        require(ref in existing and existing[ref] == git(ROOT, 'rev-parse', ref)
                and git(ROOT, 'rev-parse', existing[ref] + '^{commit}') == commits[module],
                'Missing or divergent remote RC tag for ' + module)


def pending_modules(existing, expected, versions, *, rc=None):
    desired = {'refs/tags/' + tag(m, v): expected[m] for m, v in versions.items()}
    updates = missing(existing, desired)
    # An interrupted release can have all Go tags but still need assets or npm.
    if '-rc.' in versions[CORE]:
        others = [ref.removeprefix('refs/tags/') for ref in existing
                  if ref.startswith('refs/tags/') and ref not in desired]
        require(select_candidate(others, versions[CORE]) == versions, 'Newer remote release already exists')
        for module, version in versions.items():
            reject_newer_tags(existing, module, version)
    else:
        # Exact stable targets already verified by missing() may exist on retry.
        verify_remote_rc({ref: oid for ref, oid in existing.items() if ref not in desired}, rc)
    return updates


def push(directory, url, updates, *, dry_run=False):
    if dry_run and not updates:
        # A retry can have no pending refs here. Probe the write service
        # without inventing a ref or relying on Git's default push target.
        git(directory, 'ls-remote', '--refs', '--upload-pack=git-receive-pack', url)
    if updates:
        options = ['--dry-run'] if dry_run else []
        git(directory, 'push', '--atomic', *options, url, *(oid + ':' + ref for ref, oid in updates.items()))
        if not dry_run:
            require(not missing(refs(directory, url), updates), 'Missing refs after push')


def verify_assets_parent(out, remote):
    parent = remote[MAIN]
    require(git(out, 'rev-parse', 'FETCH_HEAD') == parent, 'flint-assets main changed during preflight')
    message = git(out, 'show', '-s', '--format=%B', parent)
    stamp = re.fullmatch(r'Release v(\S+)(?: from [0-9a-f]{40}(?:[0-9a-f]{24})?)?', message)
    require(stamp and VERSION.fullmatch(stamp[1]) and remote.get('refs/tags/v' + stamp[1]) == parent,
            'Expected a tagged flint-assets release on main')
    required = {'go.mod', 'README.md', 'assets_test.go'}
    for client in ('react', 'vue'):
        required.add(f'{client}/embed.go')
        required.update(f'{client}/dist/{name}' for name in ('app.js', 'style.css', 'flint-manifest.json'))
    entries = git(out, 'ls-tree', '-r', '-z', parent)
    for entry in entries.removesuffix('\0').split('\0'):
        metadata, _, path = entry.partition('\t')
        require(metadata.startswith(('100644 blob ', '100755 blob ')) and
                (path in required or path == 'LICENSE' or path.startswith(('react/dist/', 'vue/dist/'))),
                'Unmanaged content on flint-assets main')
        required.discard(path)
    require(not required, 'Incomplete generated tree on flint-assets main')


def prepare_assets(out, source, commit, version):
    """Build a root commit for an empty repo, otherwise descend from main."""
    git(out, 'init', '--quiet', '--initial-branch=main')
    git(out, 'add', '--force', '--all')
    tree = git(out, 'write-tree')
    remote = refs(out, ASSETS)
    ref = 'refs/tags/' + version
    message = f'Release {version} from {commit}'
    if ref in remote:
        git(out, 'fetch', '--no-tags', ASSETS, ref)
        require(git(out, 'rev-parse', 'FETCH_HEAD^{tree}') == tree
                and git(out, 'show', '-s', '--format=%B', 'FETCH_HEAD') == message,
                'Remote flint-assets release differs from verified assets')
        return {}
    reject_newer_tags(remote, CORE, version)
    require(not remote or MAIN in remote, 'Expected empty flint-assets or a main branch')
    parents = []
    if MAIN in remote:
        git(out, 'fetch', '--no-tags', ASSETS, MAIN)
        verify_assets_parent(out, remote)
        parents = ['-p', remote[MAIN]]
    identity = {}
    date = git(source, 'show', '-s', '--format=%cI', commit)
    for role in ('AUTHOR', 'COMMITTER'):
        identity[f'GIT_{role}_NAME'] = 'Flint release'
        identity[f'GIT_{role}_EMAIL'] = 'release@example.invalid'
        identity[f'GIT_{role}_DATE'] = date
    revision = git(out, 'commit-tree', tree, *parents, '-m', message, identity=identity)
    return {MAIN: revision, ref: revision}


def prepare_source(work, commit, rehearsal, env):
    # Reconstruct from the verified revision, never execute or apply supplied patches.
    source, patches = prepare_candidate(work, env, ROOT, commit, 'go', rehearsal['versions'])
    expected = {CORE: commit, **rehearsal['adapterCommits']}
    require({key: hashlib.sha256(patches[key].encode()).hexdigest() for key in PATCHES}
            == rehearsal['patches'], 'Generated candidate differs from verified patches')
    for module, version in rehearsal['versions'].items():
        ref = 'refs/tags/' + tag(module, version)
        require(git(source, 'rev-parse', ref) == expected[module], 'Unexpected prepared commit for ' + module)
    return source, expected


def publish_modules(work, env, source, rehearsal, expected, updates):
    # Verify each publicly resolved dependency before publishing dependent modules.
    env = dict(env, GOMODCACHE=str(work / 'public'), GOPROXY='direct', GOSUMDB='sum.golang.org',
               GIT_ALLOW_PROTOCOL='https', GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1')
    for group in GROUPS:
        group_refs = ['refs/tags/' + tag(m, rehearsal['versions'][m]) for m in group]
        push(source, SOURCE, {ref: updates[ref] for ref in group_refs if ref in updates})
        for module in group:
            version = rehearsal['versions'][module]
            print('Verifying public module', module, version, flush=True)
            item = json.loads(run(work, env, 'go', 'mod', 'download', '-json', module + '@' + version))
            require(item['Origin']['Hash'] == expected[module] and item['Version'] == version
                    and all(item[key] == rehearsal['sums'][module][key] for key in ('Sum', 'GoModSum')),
                    'Published module differs from rehearsal: ' + module)


def sdk_order(version):
    parts = VERSION.fullmatch(version)
    require(parts, 'Unsupported npm dist-tag version. Check the public registry.')
    return (*map(int, parts.groups()[:3]), parts[4] is None, int(parts[4] or 0))


def package_exists(name, version, integrity, channel):
    try:
        context = None
        if sys.platform == 'darwin':
            paths = ssl.get_default_verify_paths()
            if not paths.cafile and not paths.capath:
                context = ssl.create_default_context(cafile='/etc/ssl/cert.pem')
        with urlopen(REGISTRY + name.replace('/', '%2f'), timeout=30, context=context) as response:
            data = json.load(response)
    except HTTPError as error:
        if error.code == 404:
            return False
        raise
    require(data['name'] == name, 'Unexpected registry result')
    current = data['dist-tags'].get(channel)
    ahead = current is not None and sdk_order(current) > sdk_order(version)
    if version not in data['versions']:
        require(not ahead and current != version, 'Refusing to downgrade npm ' + channel + ': ' + name)
        return False
    require(data['versions'][version]['dist']['integrity'] == integrity, 'Conflicting npm archive: ' + name)
    require(current == version or ahead, 'Unexpected npm dist-tag: ' + name)
    return True


def npm(work, *args):
    # Keep the literal variable reference on disk and the token only in npm's environment.
    config = work / 'npmrc'
    config.write_text('//registry.npmjs.org/:_authToken=${FLINT_PUBLISH_TOKEN}\n')
    token = run(work, minimal_env(), '/usr/bin/security', 'find-generic-password',
                '-s', 'flint.npmjs.org', '-a', 'assurrussa', '-w')
    require(token and not re.search(r'\s', token), 'Missing npm Keychain credential')
    env = dict(minimal_env(), HOME=str(work), FLINT_PUBLISH_TOKEN=token, NPM_CONFIG_USERCONFIG=str(config),
               NPM_CONFIG_GLOBALCONFIG=os.devnull, NPM_CONFIG_CACHE=str(work / 'npm-cache'))
    run(work, env, 'npm', *args, '--registry=' + REGISTRY, '--ignore-scripts', '--logs-max=0', '--loglevel=silent')


def publish(work, report, rehearsal, version, out, packages, *, rc=None):
    require(sys.platform == 'darwin' and not os.environ.get('CI'), 'Publishing requires a local macOS session')
    env = dict(minimal_env(), GOENV='off', GOWORK='off', GOTOOLCHAIN='local', GOFLAGS='-modcacherw',
               GOCACHE=str(work / 'go-build'), GIT_TERMINAL_PROMPT='0')
    source, expected = prepare_source(work, report['commit'], rehearsal, env)
    updates = pending_modules(refs(source, SOURCE), expected, rehearsal['versions'], rc=rc)
    asset_refs = prepare_assets(out, source, report['commit'], 'v' + version)
    channel = 'next' if '-rc.' in version else 'latest'
    pending = {name: path for name, (path, integrity) in packages.items()
               if not package_exists(name, version, integrity, channel)}
    push(source, SOURCE, updates, dry_run=True)
    push(out, ASSETS, asset_refs, dry_run=True)
    if pending:
        npm(work, 'whoami')
    print('Publishing verified release', version, report['commit'], flush=True)
    publish_modules(work, env, source, rehearsal, expected, updates)
    push(out, ASSETS, asset_refs)
    for name, path in pending.items():
        if package_exists(name, version, packages[name][1], channel):
            continue
        print('Publishing', name, version, flush=True)
        npm(work, 'publish', str(path), '--access=public', '--tag=' + channel)
        require(package_exists(name, version, packages[name][1], channel), 'Missing npm release: ' + name)
    print('Published. Run the separate published installation checks.')


def main():
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument('--version', required=True)
    parser.add_argument('--report', required=True, type=Path)
    parser.add_argument('--publish', action='store_true')
    args = parser.parse_args()
    require(Path.cwd().resolve() == ROOT, 'Run the publisher from the Flint repository root')
    from verify_release import verify_bundle
    report, rc = verify_bundle(args.report)
    rehearsal = json.loads((args.report.parent / 'rehearsal.json').read_text())
    validate_selection(args.version, report, rehearsal)
    verify_patches(args.report.parent, rehearsal['patches'])
    with tempfile.TemporaryDirectory(prefix='flint-local-release-') as tmp:
        work = Path(tmp)
        out, packages = stage(work, report, args.version)
        if args.publish:
            publish(work, report, rehearsal, args.version, out, packages, rc=rc)
        else:
            print('Verified local files for', args.version, report['commit'])


if __name__ == '__main__':
    try:
        main()
    except Invalid as error:
        raise SystemExit(str(error)) from None
    except (OSError, subprocess.SubprocessError, ValueError, KeyError, tarfile.TarError) as error:
        raise SystemExit('Release stopped: ' + type(error).__name__) from None
