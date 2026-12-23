"""Checked-in release series, supported direct upgrades and toolchain pins."""
import json
from pathlib import Path
import re
import sys

from release_modules import ANALYTICS, AUTHHUB, CORE, MCP, MODULES, OIDC

CONFIG = Path(__file__).resolve().parents[1] / 'testdata/release/versions.json'
PINS = json.loads(CONFIG.read_text())
SERIES = PINS['modules']
STABLE = r'v[01]\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)'
RC_SUFFIX = r'(?:-rc\.[1-9][0-9]*)?'
BASELINE = 'd8ec20ff82e08480625ce901be523b3de6eb26ff'
CHECKPOINT = 'd8ec20ff82e08480625ce901be523b3de6eb26ff'


def number(version):
    if not isinstance(version, str) or not re.fullmatch(STABLE, version):
        raise ValueError('Expected a stable module version without build metadata')
    return tuple(map(int, version[1:].split('.')))


def matches(module, version):
    return isinstance(version, str) and bool(re.fullmatch(re.escape(SERIES[module]) + RC_SUFFIX, version))


def supported(sources, target):
    """Only declared direct paths are supported. Empty means the first release."""
    end = number(target)
    if (not isinstance(sources, list) or not all(isinstance(source, str) for source in sources)
            or len(set(sources)) != len(sources)):
        raise ValueError('List each supported stable source exactly once')
    for source in sources:
        start = number(source)
        if start[0] != end[0] or start >= end:
            raise ValueError('Unsupported upgrade path. Choose an earlier stable version of the same major.')
    return sorted(sources, key=number, reverse=True)


def stable_sources(tags, sources, target):
    allowed = supported(sources, target)
    available = {tag for tag in tags if re.fullmatch(STABLE, tag)
                 and number(tag)[0] == number(target)[0] and number(tag) < number(target)}
    if not set(allowed) <= available:
        raise ValueError('Missing supported stable ancestor. Fetch the full history and release tags.')
    if available and (not allowed or allowed[0] != max(available, key=number)):
        raise ValueError('The preceding stable release is missing from upgradeFrom')
    return allowed


def shared_dependencies(selected):
    if ANALYTICS in selected:
        profile = 'analytics'
    elif any(module in selected for module in (AUTHHUB, MCP, OIDC)):
        profile = 'oauth'
    else:
        profile = 'core'
    return {'go.laravel.com': PINS['laravel'], **PINS['dependencies'][profile]}


def validate_pins():
    if SERIES.keys() != MODULES.keys():
        raise ValueError('Pin the core and every registered adapter in versions.json')
    for version in SERIES.values():
        number(version)
    supported(PINS['upgradeFrom'], SERIES[CORE])
    number(PINS['laravel'])
    number(PINS['template']['tag'])
    if not (re.fullmatch(r'go1\.\d+\.\d+', PINS['go']) and
            re.fullmatch(r'[0-9a-f]{40}', PINS['template']['commit'])):
        raise ValueError('Pin an exact Go version and Laravel Go template commit')


def rc_upgrade_target(source, target):
    """The explicit first-release RC rehearsal never adds a stable upgrade source."""
    if (SERIES[CORE] != 'v1.0.0' or not matches(CORE, source) or '-rc.' not in source
            or int(source.split('.')[-1]) < 3):
        raise ValueError('Unsupported RC upgrade source. Start at v1.0.0-rc.3 or a later RC of the same series.')
    if not matches(CORE, target):
        raise ValueError('Upgrade target is outside the configured release series')
    if '-rc.' in target and int(target.split('.')[-1]) <= int(source.split('.')[-1]):
        raise ValueError('The target must be a newer RC or the stable release')


def matrix_source(source, target):
    versions = supported(PINS['upgradeFrom'], SERIES[CORE])
    if not source:
        source = versions[0] if versions else BASELINE
    tagged = source.removeprefix('refs/tags/')
    if re.match(r'^v[0-9]', tagged):
        target = target.removeprefix('refs/tags/')
        if '-rc.' in tagged:
            rc_upgrade_target(tagged, target if re.match(r'^v[0-9]', target) else SERIES[CORE])
            return 'refs/tags/' + tagged
        if tagged not in versions:
            raise ValueError('Unsupported direct upgrade. Use a stable source listed in versions.json upgradeFrom.')
        if re.match(r'^v[0-9]', target) and not matches(CORE, target):
            raise ValueError('Upgrade target is outside the configured release series')
        return 'refs/tags/' + tagged
    return source


validate_pins()

if __name__ == '__main__':
    try:
        print(matrix_source(sys.argv[1], sys.argv[2]))
    except ValueError as error:
        sys.exit(str(error))
