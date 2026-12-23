"""Build an explicit RC matrix pair with independent client versions."""
import json
import os
from pathlib import Path
import subprocess

from fixture_env import fixture_environment
from release_candidate import candidate_number
from release_modules import CORE
from release_policy import PINS, SERIES, rc_upgrade_target
from upgrade_client import archive_proof


def rc_sdk_versions(source, target, before, after, env, repo=Path('.')):
    """Use exact Git tags when present, otherwise select a local candidate or stable build."""
    if subprocess.run(['git', 'merge-base', '--is-ancestor', before, after], cwd=repo).returncode:
        raise ValueError('The selected RC must be an ancestor of the upgrade target')
    if not target:
        tags = subprocess.check_output(['git', 'tag', '--points-at', after, '--list', 'v[0-9]*'],
                                       cwd=repo, text=True).splitlines()
        if SERIES[CORE] in tags:
            target = SERIES[CORE]
        elif len(tags) == 1:
            target = tags[0]
        elif tags:
            raise ValueError('Multiple target tags. Select an exact FLINT_TEST_UPGRADE_TO.')
    sdk = env.get('FLINT_SDK_VERSION', '').strip().removeprefix('v')
    if env.get('FLINT_CANDIDATE_RC'):
        candidate = f"{PINS['sdk']}-rc.{candidate_number(env['FLINT_CANDIDATE_RC'])}"
        if sdk and sdk != candidate:
            raise ValueError('FLINT_SDK_VERSION and FLINT_CANDIDATE_RC disagree')
        sdk = candidate
    if target and sdk and 'v' + sdk != target:
        raise ValueError('Selected SDK version does not match the upgrade target tag')
    target = target or 'v' + (sdk or PINS['sdk'])
    rc_upgrade_target(source, target)
    return source.removeprefix('v'), target.removeprefix('v')


def build_sdk(source, version=None):
    """Only Git archive exports are rebuilt for the versioned matrix."""
    node_modules = source / 'ui/node_modules'
    if not node_modules.exists():
        node_modules.symlink_to((Path.cwd() / 'ui/node_modules').resolve(), target_is_directory=True)
    npm_bin = os.environ.get('NPM', 'npm')
    env = fixture_environment()
    if version:
        env['FLINT_SDK_VERSION'] = version
        env.pop('FLINT_CANDIDATE_RC', None)
        if '-rc.' in version:
            env['FLINT_CANDIDATE_RC'] = version.split('.')[-1]
    for script in ('build', 'pack-sdk'):
        subprocess.run([npm_bin, '--prefix', source / 'ui', 'run', script], check=True, env=env)
    if version:
        for client in ('react', 'vue'):
            manifest = json.loads((source / f'ui/dist/{client}/flint-manifest.json').read_text())
            if manifest['client'] != client or manifest['sdkVersion'] != version:
                raise ValueError(f'{client}: expected upgrade SDK {version} in the manifest')
            for package in (f'flint-{client}', f'flint-{client}-components'):
                tgz = source / f'ui/sdk/{package}.tgz'
                proof = archive_proof(tgz.read_bytes(), f'@assurrussa/{package}')
                if proof['version'] != version:
                    raise ValueError(f'{package}: expected upgrade SDK {version} in the archive')
