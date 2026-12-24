"""Build or verify a local candidate. No registry writes, credentials or release refs."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

import real_media
import release_check as gate
from build_flint_assets import build_assets_module
from check_fast import ensure_unfiltered_node
from fixture_env import fixture_environment
from go_modules import ensure_unfiltered
from release_candidate import tag, rehearsal_versions
from release_evidence import Invalid, integration_set, require, verify_patches
from release_modules import CORE
from release_policy import PINS, matches

ROOT = gate.ROOT
STEPS = ('ui-build', 'starter-web', 'assets', 'release-check', 'sqlite-quickstart',
         'docs-check', 'docs-test-site', 'parity', 'real-media')
FILES = ('report.json', 'rehearsal.json', 'real-media.json')


def version_for(env):
    rc = env.get('FLINT_CANDIDATE_RC')
    require(not (rc and env.get('FLINT_RC_REPORT')), 'Cannot combine local RC selection with stable promotion')
    fallback = PINS['sdk'] if env.get('FLINT_RC_REPORT') else gate.expected_sdk_version('local', None, rc or '4')
    selected = env.get('VERSION') or env.get('FLINT_SDK_VERSION') or fallback
    require(matches(CORE, 'v' + selected) and (not rc or selected == fallback)
            and (not env.get('FLINT_SDK_VERSION') or env['FLINT_SDK_VERSION'] == selected),
            'Set a single matching VERSION, FLINT_CANDIDATE_RC and FLINT_SDK_VERSION')
    return selected


def build_assets(out):
    require(not out.is_symlink() and (not out.exists() or (out.is_dir() and not any(out.iterdir()))),
            'Use a fresh empty directory for staging assets')
    build_assets_module(ROOT / 'ui/dist', out)
    subprocess.run([os.getenv('GO', 'go'), '-C', out, 'test', '-count=1', './...'],
                   env=fixture_environment(), check=True)


def read(path):
    require(path.is_file() and not path.is_symlink(), 'Missing verification file ' + path.name)
    return json.loads(path.read_bytes())


def digests(directory):
    return {name: hashlib.sha256((directory / name).read_bytes()).hexdigest() for name in FILES}


def verify_processor(data, commit):
    processor = data['processor']
    require(data['flint'] == commit and processor['version'] == real_media.VERSION
            and processor['commit'] == real_media.REVISION and data['simulatedJobStates'] is False
            and data['browser'] == 'Chromium' and set(processor['tools']) == {'ffmpeg', 'vips', 'vipsthumbnail'},
            'Wrong processor or checkout')
    expected = []
    for test, protocol in [(real_media.BROWSER, 'per-attempt proof'), (real_media.RECOVERY, 'per-attempt proof'),
                           (real_media.BROWSER, 'legacy HMAC')]:
        expected.append(dict(test=test, protocol=protocol, passed=real_media.expected_cases(test)[1:]))
    require(data['runs'] == expected, 'Missing browser or recovery cases from the real processor')


def verified_tags(report, rehearsal):
    # A failed publish may already have pushed a prefix of the rehearsed set.
    # After a fetch, tolerate only those exact commits when resuming.
    require(gate.comparison_for(report) == (report['base'], report['baseTag']), 'Release comparison changed')
    labels = set(gate.git('tag', '--list').splitlines())
    commits = {CORE: report['commit'], **rehearsal['adapterCommits']}
    for module, version in report['rehearsalVersions'].items():
        label = tag(module, version)
        if label in labels:
            require(gate.git('rev-parse', 'refs/tags/' + label) == commits[module], 'Conflicting tag ' + label)
            labels.remove(label)
    require(rehearsal_versions(labels, report.get('candidateRC'), promotion=report['promotion'])
            == report['rehearsalVersions'], 'Different release candidate')


def verify_bundle(path, *, pending=None):
    """Revalidate the retained evidence before staging any publication."""
    directory = path.parent
    summary = read(directory / 'verify.json') if pending is None else pending
    report = read(path)
    require(path.name == 'report.json' and (pending is not None or summary['passed'] is True) and report['passed'] is True
            and report['mode'] == 'local' and report['tag'] is None and report['pins'] == PINS
            and summary['version'] == report['versions']['sdk'] and summary['commit'] == report['commit']
            and not report['dirty'] and gate.identity() == {k: report[k] for k in ('commit', 'tree', 'dirty')},
            'Verification requires the same clean local HEAD')
    require(set(summary['steps']) == set(STEPS) and all(v['status'] == 'pass' for v in summary['steps'].values())
            and summary['sha256'] == digests(directory), 'Incomplete or modified release evidence')
    require(report['artifacts'] == gate.artifacts(report['commit'])
            and report['contentProof'] == gate.content_proof(report['commit'])
            and report['upgradeSources'] == gate.source_records(report['commit']), 'Changed artifacts or upgrade sources')
    gate.verify_files(report, directory)
    rehearsal = read(directory / 'rehearsal.json')
    candidate = integration_set(rehearsal, report, rehearsal=True)
    candidate['patches'] = verify_patches(directory, rehearsal['patches'])
    require(candidate == read(directory / 'test-integrations.json')['result']['candidate'],
            'Rehearsal differs from the installation checks')
    verify_processor(read(directory / 'real-media.json'), report['commit'])
    verified_tags(report, rehearsal)
    # Pass the exact verified RC snapshot to the publisher, without reopening its file.
    return report, gate.verify_rc(report) if report['promotion'] else None


def parity():
    for locale, widths in [('en', None), ('ru', '390,1280')]:
        env = fixture_environment()
        env.update(FLINT_UX_LOCALE=locale, FLINT_UX_STRICT='1', FLINT_UX_PARITY='1',
                   FLINT_UX_CONCURRENCY=str(min(3, gate.concurrency(os.environ))))
        if widths:
            env['FLINT_UX_WIDTHS'] = widths
        for states in ('0', '1'):
            subprocess.run(['node', 'ui/tools/ux-matrix.mjs'], check=True, env=dict(env, FLINT_UX_STATES=states))


def verify(version, directory):
    ensure_unfiltered_node(os.environ)
    initial = gate.identity()
    require(not initial['dirty'], 'Verification requires a clean checkout')
    require(os.getenv('FLINT_RELEASE_MODE', 'local') == 'local' and not os.getenv('FLINT_RELEASE'),
            'Use release-check for previously published modules')
    require(('-rc.' in version) != bool(os.getenv('FLINT_RC_REPORT')),
            'Stable requires FLINT_RC_REPORT. Do not supply it for an RC.')
    source = Path(os.getenv('FLINT_TEST_MEDIA_RESIZER_SOURCE', ROOT.parent / 'media-resizer')).resolve()
    require(source.is_dir(), 'Set FLINT_TEST_MEDIA_RESIZER_SOURCE to the Media Resizer checkout')
    subprocess.run(['git', '-C', source, 'cat-file', '-e', real_media.REVISION + '^{commit}'], check=True)
    env = fixture_environment('GO', 'NPM', 'GOLANGCI_LINT', 'FLINT_FIRST_LOGIN_TEMPLATE',
                              'FLINT_TEST_VIPS_IMAGE', 'FLINT_TEST_SERIAL', 'FLINT_CHECK_JOBS',
                              'FLINT_INNER_WORKERS')
    env.setdefault('FLINT_CHECK_JOBS', '2')
    env.setdefault('FLINT_INNER_WORKERS', '2')
    env.update(FLINT_REPORT_DIR=str(directory), FLINT_TEST_MEDIA_RESIZER_SOURCE=str(source))
    summary = dict(commit=initial['commit'], version=version, passed=False, steps={})
    target = directory / 'verify.json'
    gate.write(target, summary)
    start = time.monotonic()
    print('Verification directory', directory, flush=True)

    def step(name, fn):
        before = time.monotonic()
        print('Starting', name, flush=True)
        status = 'fail'
        try:
            require(not fn(), 'Failed ' + name)
            require(gate.identity() == initial, 'Checkout changed during ' + name)
            status = 'pass'
        finally:
            seconds = round(time.monotonic() - before, 2)
            summary['steps'][name] = dict(status=status, seconds=seconds)
            print(status, name, seconds, flush=True)

    def command(name, *args):
        step(name, lambda: subprocess.run(args, env=env, check=True).returncode)

    def additional():
        command('sqlite-quickstart', 'make', 'test-sqlite-quickstart')
        command('docs-check', 'make', 'verify-docs')
        command('docs-test-site', 'make', 'docs-test-site')
        step('parity', parity)

    try:
        command('ui-build', 'make', 'ui-build')
        command('starter-web', env.get('NPM', 'npm'), '--prefix', 'examples/starter/web', 'run', 'build')
        with tempfile.TemporaryDirectory() as tmp:
            step('assets', lambda: build_assets(Path(tmp) / 'assets'))
        # The SQL scheduler owns the shared gates. Keep the extra workflows
        # bounded and the same in serial mode. Neither writes the client trees.
        with ThreadPoolExecutor(max_workers=min(2, gate.concurrency(env))) as pool:
            jobs = [
                pool.submit(step, 'release-check', lambda: gate.run_release(
                    directory, os.getenv('FLINT_CANDIDATE_RC'), starter_ready=True)),
                pool.submit(command, 'real-media', sys.executable, '-B', 'scripts/real_media.py'),
                pool.submit(additional),
            ]
            for job in jobs:
                job.result()
        summary.update(sha256=digests(directory))
        verify_bundle(directory / 'report.json', pending=summary)
        summary['passed'] = True
    except BaseException:
        summary['passed'] = False
        raise
    finally:
        summary['seconds'] = round(time.monotonic() - start, 2)
        gate.write(target, summary)
    print('Verified', version, initial['commit'], 'in', summary['seconds'], 'seconds', directory, flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--build-only', action='store_true')
    parser.add_argument('--out', type=Path)
    args = parser.parse_args()
    os.chdir(ROOT)
    version = version_for(os.environ)
    ensure_unfiltered(os.environ)
    os.environ['FLINT_SDK_VERSION'] = version
    if '-rc.' in version:
        os.environ['FLINT_CANDIDATE_RC'] = version.split('-rc.')[1]
    os.environ.setdefault('FLINT_CHECK_JOBS', '2')
    os.environ.setdefault('FLINT_INNER_WORKERS', '2')
    if args.build_only:
        out = args.out or Path(tempfile.mkdtemp(prefix='flint-preview-')) / 'flint-assets'
        subprocess.run(['make', 'ui-build'], check=True)
        build_assets(out)
        print('Staged', version, out, 'and four packages in ui/sdk')
        return
    parent = Path(os.getenv('FLINT_REPORT_DIR', tempfile.gettempdir())).resolve()
    require(parent != ROOT and ROOT not in parent.parents, 'Choose a directory outside the checkout')
    parent.mkdir(parents=True, exist_ok=True)
    verify(version, Path(tempfile.mkdtemp(prefix='flint-verify-', dir=parent)))


if __name__ == '__main__':
    try:
        main()
    except (Invalid, ValueError, subprocess.CalledProcessError) as error:
        raise SystemExit(str(error)) from None
