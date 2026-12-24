"""Prepare Flint module pins and verify narrowly scoped adapter tag changes."""
import re
import subprocess

CORE = 'github.com/assurrussa/flint'
UPLOADS, MCP, MEDIA, ANALYTICS, AUTHHUB, NOTIFYHUB, OIDC, LOCKS = (
    f'{CORE}/integrations/{name}'
    for name in ('gouploads', 'mcp', 'mediaresizer', 'analytics', 'authhub', 'notifyhub', 'oidc', 'locks')
)
MODULES = {
    CORE: 'FLINT_RELEASE',
    UPLOADS: 'FLINT_GOUPLOADS_VERSION',
    MCP: 'FLINT_MCP_VERSION',
    MEDIA: 'FLINT_MEDIARESIZER_VERSION',
    ANALYTICS: 'FLINT_ANALYTICS_VERSION',
    AUTHHUB: 'FLINT_AUTHHUB_VERSION',
    NOTIFYHUB: 'FLINT_NOTIFYHUB_VERSION',
    OIDC: 'FLINT_OIDC_VERSION',
    LOCKS: 'FLINT_LOCKS_VERSION',
}
ADAPTERS = tuple(path for path in MODULES if path != CORE)
ADAPTER_DIRS = tuple(path.removeprefix(CORE + '/') for path in ADAPTERS)
DEPENDENCIES = {
    UPLOADS: {CORE},
    MCP: {CORE},
    MEDIA: {CORE, UPLOADS},
    ANALYTICS: {CORE},
    AUTHHUB: {CORE},
    NOTIFYHUB: {CORE},
    OIDC: {CORE},
    LOCKS: set(),
    CORE + '/examples/starter': set(MODULES),
}


def _requirements(manifest):
    """Locate the direct requirements in Flint's formatted Go manifests."""
    owners = re.findall(r'^module (\S+)$', manifest, re.M)
    if len(owners) != 1 or owners[0] not in DEPENDENCIES:
        raise SystemExit('Expected a Flint adapter or Starter manifest')
    required = DEPENDENCIES[owners[0]]
    entries = {}
    block = False
    for index, line in enumerate(manifest.splitlines()):
        if line == 'require (' or line == ')':
            block = line == 'require ('
            continue
        if not block and not line.startswith('require '):
            continue
        parts = line.removeprefix('require ').split()
        if not parts or parts[0] not in MODULES:
            continue
        if len(parts) != 2 or parts[0] in entries:
            raise SystemExit('Expected one direct requirement per Flint dependency')
        entries[parts[0]] = (index, parts[1])
    if entries.keys() != required:
        raise SystemExit('Wrong set of Flint requirements')
    return owners[0], entries


def _rewrite(manifest, checksums, pins):
    _, entries = _requirements(manifest)
    if pins.keys() != entries.keys():
        raise SystemExit('Wrong set of Flint pins')
    lines = manifest.splitlines(keepends=True)
    # Do not run tidy here. Local replace directives hide the published
    # checksums, and unrelated requirements must retain their exact bytes.
    sums = [line for line in checksums.splitlines(keepends=True) if line.partition(' ')[0] not in pins]
    for path, (index, old) in entries.items():
        item = pins[path]
        version = item.get('Version', '')
        if item.get('Path', path) != path or not re.fullmatch(r'v[01]\.\d+\.\d+(?:-rc\.[1-9]\d*)?', version):
            raise SystemExit('Expected a matching, versioned Flint module')
        lines[index] = lines[index].replace(old, version, 1)
        pair = []
        for suffix, field in (('', 'Sum'), ('/go.mod', 'GoModSum')):
            value = item.get(field, '')
            if not re.fullmatch(r'h1:[A-Za-z0-9+/]{43}=', value):
                raise SystemExit(f'Invalid {field} for {path}')
            pair.append(f'{path} {version}{suffix} {value}\n')
        start = next((i for i, line in enumerate(sums) if line.partition(' ')[0] > path), len(sums))
        sums[start:start] = pair
    return ''.join(lines), ''.join(sums)


def pin_dependencies(folder, pins):
    """Update only the required Flint versions and their canonical Go checksums."""
    files = (folder / 'go.mod', folder / 'go.sum')
    if any(path.is_symlink() or not path.is_file() for path in files):
        raise SystemExit('Expected regular go.mod and go.sum files')
    result = _rewrite(*(path.read_bytes().decode() for path in files), pins)
    for path, text in zip(files, result):
        path.write_bytes(text.encode())


def verify_adapter(root, env, commit, module, revision):
    """Adapter tags can follow core solely to record final Flint versions and sums."""
    if module not in ADAPTERS:
        raise SystemExit('Unexpected adapter module')
    folder = module.removeprefix(CORE + '/')

    def git(*args):
        try:
            return subprocess.check_output(['git', *args], cwd=root, env=env, stderr=subprocess.PIPE)
        except subprocess.CalledProcessError as error:
            raise SystemExit(f'Cannot verify {module} against the release commit') from error

    git('merge-base', '--is-ancestor', commit, revision)
    # Go adds the root license to nested modules. Parent attributes can also
    # change the archive even when every source in the module is identical.
    diff = git('diff', '--no-renames', '--raw', '-z', commit, revision, '--',
               folder, 'LICENSE', '.gitattributes', 'integrations/.gitattributes')
    if not diff:
        return
    allowed = {f'{folder}/{name}'.encode() for name in ('go.mod', 'go.sum')}
    fields = iter(diff.split(b'\0')[:-1])
    for change, path in zip(fields, fields):
        if path not in allowed or not change.startswith(b':100644 100644 '):
            raise SystemExit(f'{module} sources differ from the release commit')

    def read(ref):
        return tuple(git('show', f'{ref}:{folder}/{name}').decode() for name in ('go.mod', 'go.sum'))

    # Reconstruct the only permitted change, then compare both files byte for byte.
    manifest, checksums = read(revision)
    owner, entries = _requirements(manifest)
    if owner != module:
        raise SystemExit('Adapter path and module declaration differ')
    pins = {path: {'Version': version} for path, (_, version) in entries.items()}
    for line in checksums.splitlines():
        parts = line.split()
        if len(parts) == 3 and parts[0] in pins:
            path, version, value = parts
            field = 'GoModSum' if version.endswith('/go.mod') else 'Sum'
            pins[path][field] = value
    if _rewrite(*read(commit), pins) != (manifest, checksums):
        raise SystemExit(f'{module} changed beyond Flint dependency pins')
