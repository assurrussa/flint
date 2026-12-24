"""Construct the proposed version set in a disposable, remote-free repository."""
import json
import os
import re
import subprocess

from release_policy import SERIES, matches
from release_modules import ADAPTERS, CORE, DEPENDENCIES, UPLOADS, MEDIA, MODULES, pin_dependencies

PATCHES = ('01-core-adapters.patch', '02-mediaresizer.patch', '03-starter.patch')


class ReleasedSeries(ValueError):
    """A module in the proposed set has already reached stable."""


def release_versions(env):
    versions = {path: env.get(key, '') for path, key in MODULES.items()}
    for path, version in versions.items():
        if not matches(path, version):
            raise SystemExit(f'Supply an exact {SERIES[path]} release or RC tag in {MODULES[path]}')
        if ('-rc.' in version) != ('-rc.' in versions[CORE]):
            raise SystemExit('Use the same release channel for core and every adapter')
    return versions


def documented_versions(core, guide):
    """Before tags, all modules use one revision. Tagged modules have independent versions."""
    message = 'Document exactly one pinned installation command for each integration'
    pins = {CORE: core}
    for line in guide.splitlines():
        args = line.split()
        if args[:2] != ['go', 'get'] or CORE + '/integrations/' not in line:
            continue
        if len(args) != 3:
            raise SystemExit(message)
        path, _, version = args[2].partition('@')
        if path not in ADAPTERS or path in pins or not version:
            raise SystemExit(message)
        pins[path] = version
    if pins.keys() != MODULES.keys():
        raise SystemExit(message)
    if re.fullmatch(r'v[01]\.\d+\.\d+-(?:(?:rc\.\d+\.)?0\.)?\d{14}-[a-f0-9]{12}', core):
        if set(pins.values()) != {core}:
            raise SystemExit('Expected every integration to use the documented Flint revision')
        return pins
    return release_versions({MODULES[path]: pin for path, pin in pins.items()})


def tag(module, version):
    return version if module == CORE else module.removeprefix(CORE + '/') + '/' + version


def next_candidate(tags):
    """Reserve no names. Avoid reusing any locally known RC number in the set."""
    tags = set(tags)
    for path, stable in SERIES.items():
        if tag(path, stable) in tags:
            raise ReleasedSeries(f'{path} {stable} is already stable. Update the proposed series in versions.json.')
    prefixes = {path: SERIES[path] + '-rc.' for path in MODULES}
    names = '|'.join(re.escape(tag(path, prefix)) for path, prefix in prefixes.items())
    pattern = re.compile(r'(?:' + names + r')([1-9][0-9]*)')
    latest = max((int(m[1]) for name in tags if (m := pattern.fullmatch(name))), default=0)
    return {path: prefix + str(latest + 1) for path, prefix in prefixes.items()}


def candidate_number(candidate):
    if not isinstance(candidate, str):
        raise ValueError('Candidate RC must be a string')
    for prefix in (f'{SERIES[CORE]}-rc.', 'rc.', ''):
        if candidate.startswith(prefix):
            number = candidate.removeprefix(prefix)
            if re.fullmatch(r'[1-9][0-9]*', number):
                return int(number)
            break
    raise ValueError(f'Invalid candidate RC {candidate!r}; expected N, rc.N, or {SERIES[CORE]}-rc.N')


def select_candidate(tags, candidate=None):
    """Select either the next candidate or an explicit, strictly newer RC number."""
    if candidate is None or candidate == '':
        return next_candidate(tags)
    number = candidate_number(candidate)
    tags = set(tags)
    for path, stable in SERIES.items():
        if tag(path, stable) in tags:
            raise ReleasedSeries(f'{path} {stable} is already stable. Update the proposed series in versions.json.')
    prefixes = {path: SERIES[path] + '-rc.' for path in MODULES}
    names = '|'.join(re.escape(tag(path, prefix)) for path, prefix in prefixes.items())
    pattern = re.compile(r'(?:' + names + r')([1-9][0-9]*)')
    latest = max((int(m[1]) for name in tags if (m := pattern.fullmatch(name))), default=0)
    if number <= latest:
        raise ValueError(f'Candidate RC {number} must be greater than existing rc.{latest}')
    return {path: prefix + str(number) for path, prefix in prefixes.items()}


def rehearsal_versions(tags, candidate=None, *, promotion=False):
    """Use stable pins only after the release gate verifies the published RC."""
    if not promotion:
        return select_candidate(tags, candidate)
    if candidate is not None:
        raise ValueError('Cannot combine local candidate RC selection with stable promotion')
    # Preserve the no-overwrite guard for core and every adapter.
    next_candidate(tags)
    return dict(SERIES)


def verify_published_refs(work, env, versions, expected):
    """Content checksums alone cannot distinguish two commits with identical module contents."""
    refs = {path: 'refs/tags/' + tag(path, version) for path, version in versions.items()}
    patterns = [pattern for ref in refs.values() for pattern in (ref, ref + '^{}')]
    # Run outside the checkout so its local url.*.insteadOf cannot select a mirror.
    remote = dict(env, GIT_ALLOW_PROTOCOL='https', GIT_CONFIG_NOSYSTEM='1', GIT_CEILING_DIRECTORIES=str(work.parent),
                  GIT_CONFIG_GLOBAL=os.devnull, GIT_TERMINAL_PROMPT='0')
    lines = subprocess.check_output(['git', 'ls-remote', '--tags', 'https://' + CORE + '.git', *patterns],
                                    cwd=work, env=remote, timeout=90, text=True)
    ids = {}
    for line in lines.splitlines():
        oid, ref = line.split('\t')
        if ref in ids:
            raise SystemExit('Duplicate published tag')
        ids[ref] = oid
    for path, ref in refs.items():
        if ref not in ids or ids.get(ref + '^{}', ids[ref]) != expected[path]:
            raise SystemExit(f'Missing or divergent published tag for {path}')


def local_source(env, repo, cache):
    # Limit *only* the Go process that reads the local Git history to file://.
    return dict(env, GOPROXY='direct', GOMODCACHE=str(cache), GONOSUMDB=CORE, GOENV='off',
                GIT_ALLOW_PROTOCOL='file', GIT_CONFIG_NOSYSTEM='1', GIT_CONFIG_GLOBAL=os.devnull,
                GIT_CONFIG_COUNT='1', GIT_CONFIG_KEY_0=f'url.{repo.as_uri()}.insteadOf',
                GIT_CONFIG_VALUE_0='https://' + CORE)


def prepare_candidate(work, env, root, commit, go, versions):
    """Return the private repository and the exact diffs for the maintainer to review.

    Each checksum is computed after its dependency is committed. A second
    cache in the consumer check verifies the final set from scratch.
    """
    checkout = work / 'source'
    git_env = dict(env, GIT_ALLOW_PROTOCOL='file', GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1')

    def git(*args, cwd=checkout):
        return subprocess.check_output(['git', '-c', 'core.hooksPath=' + os.devnull, *args],
                                       cwd=cwd, env=git_env, text=True)

    git('clone', '--quiet', '--no-tags', '--no-checkout', '--shared', str(root), str(checkout), cwd=work)
    git('remote', 'remove', 'origin')
    git('checkout', '-q', '--detach', commit)
    if git('remote').strip() or git('rev-parse', 'HEAD').strip() != commit:
        raise SystemExit('Expected an isolated checkout at the requested commit')
    # Fixed identity and timestamps make the rehearsal repeatable on other hosts.
    for role in ('AUTHOR', 'COMMITTER'):
        git_env[f'GIT_{role}_NAME'] = 'Flint rehearsal'
        git_env[f'GIT_{role}_EMAIL'] = 'rehearsal@example.invalid'
        git_env[f'GIT_{role}_DATE'] = git('show', '-s', '--format=%cI', commit).strip()

    local = local_source(env, checkout, work / 'pin-cache')
    pins, patches = {}, {}

    def freeze(path):
        version = versions[path]
        git('tag', tag(path, version))
        result = subprocess.check_output([go, 'mod', 'download', '-json', path + '@' + version],
                                         cwd=work, env=local, text=True)
        item = json.loads(result)
        if item['Origin']['Hash'] != git('rev-parse', 'HEAD').strip() or item['Version'] != version:
            raise SystemExit('Unexpected source for staged release dependency')
        pins[path] = item

    def record(name, folders):
        files = [folder + '/' + filename for folder in folders for filename in ('go.mod', 'go.sum')]
        git('add', '--', *files)
        patches[name] = git('diff', '--cached', '--full-index', '--no-ext-diff', '--no-renames', '--', *files)
        if patches[name]:
            git('commit', '--quiet', '-m', 'Prepare ' + name)

    freeze(CORE)
    direct = [path for path in ADAPTERS if path != MEDIA]
    for module in direct:
        if DEPENDENCIES[module]:
            pin_dependencies(checkout / module.removeprefix(CORE + '/'), {key: pins[key] for key in DEPENDENCIES[module]})
    record(PATCHES[0], [path.removeprefix(CORE + '/') for path in direct if DEPENDENCIES[path]])
    for module in direct:
        freeze(module)
    pin_dependencies(checkout / 'integrations/mediaresizer', {key: pins[key] for key in (CORE, UPLOADS)})
    record(PATCHES[1], ['integrations/mediaresizer'])
    freeze(MEDIA)
    pin_dependencies(checkout / 'examples/starter', pins)
    record(PATCHES[2], ['examples/starter'])
    return checkout, patches
