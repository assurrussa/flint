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
    npm_bin = os.environ.get('NPM', 'npm')
    env = fixture_environment()
    if version:
        env['FLINT_SDK_VERSION'] = version
        env.pop('FLINT_CANDIDATE_RC', None)
        if '-rc.' in version:
            env['FLINT_CANDIDATE_RC'] = version.split('.')[-1]
    # Each exported revision owns its exact dependency tree and Vite cache.
    # Never let npm ci remove an existing checkout's node_modules.
    if source.resolve() != Path.cwd().resolve():
        if (source / 'ui/node_modules').is_symlink():
            raise ValueError('Refusing shared upgrade dependencies')
        # An absolute --prefix through the macOS /var symlink can make npm
        # resolve the root package as an additional dependency.
        subprocess.run([npm_bin, 'ci', '--prefer-offline', '--no-audit', '--no-fund'],
                       cwd=source / 'ui', check=True, env=env)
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
