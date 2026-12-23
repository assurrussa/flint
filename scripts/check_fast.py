"""One warm development loop. Full checks never read this UI success stamp."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
UI = ROOT / 'ui'
# These suites open built archives or check the output of Vite. All new
# *.test.ts files enter the source suite by default and every file runs in check.
PACKAGED = {'api-contract', 'buildAssets', 'codeSplitCssLayers', 'sdkIdentity'}
NODE_FILTERS = {'--test-name-pattern', '--test-skip-pattern', '--test-only', '--test-shard',
                '--test-rerun-failures', '--experimental-test-tag-filter', '--test-tag-filter'}


def ensure_unfiltered_node(env):
    """Check direct options and the options npm passes to its child processes."""
    for key, value in env.items():
        if key.upper() not in ('NODE_OPTIONS', 'NPM_CONFIG_NODE_OPTIONS'):
            continue
        # Node joins double-quoted parts inside a flag. Shell quoting rules
        # would also hide flags after a backslash-space or a single quote.
        for flag in value.replace('"', '').split():
            name = flag.partition('=')[0].strip("'").replace('_', '-')
            if name in NODE_FILTERS:
                raise SystemExit(f'{key} {name} can change test selection. Run the suite without filters.')


def ui_inputs(ui):
    for directory in ('src', 'tools', 'scaffold', 'node_modules', '../examples/starter/web/testdata/consumer'):
        for parent, dirs, files in os.walk(ui / directory):
            dirs[:] = sorted(d for d in dirs if d not in ('.cache', '.vite', '.vite-temp'))
            for name in sorted(files):
                yield Path(parent) / name
    yield from sorted(p for p in ui.iterdir() if p.is_file())
    yield Path(__file__)


def fingerprint(ui, node, tests):
    digest = hashlib.sha256()
    context = {k: v for k, v in sorted(os.environ.items())
               if k.startswith(('NODE_', 'FLINT_SDK_', 'LC_')) or k.upper() in (
                   'NPM', 'PATH', 'TZ', 'LANG', 'CI', 'NPM_CONFIG_SCRIPT_SHELL',
                   'NPM_CONFIG_NODE_OPTIONS', 'NPM_CONFIG_IGNORE_SCRIPTS', 'NPM_CONFIG_IF_PRESENT')}
    digest.update(json.dumps([str(ui), node, tests, context]).encode())
    for path in ui_inputs(ui):
        digest.update(str(path.relative_to(ui) if path.is_relative_to(ui) else path).encode() + b'\0')
        digest.update(hashlib.sha256(path.read_bytes()).digest())
    return digest.hexdigest()


def complete_node_run(output):
    counts = re.findall(r'^# (tests|pass|fail|cancelled|skipped|todo) (\d+)$', output, re.M)
    stats = {key: int(value) for key, value in counts}
    tests = stats.get('tests', 0)
    return len(counts) == 6 and tests > 0 and stats == {
        'tests': tests, 'pass': tests, 'fail': 0, 'cancelled': 0, 'skipped': 0, 'todo': 0}


def timed(label, cmd, cwd=ROOT, *, node_tests=False):
    start = time.monotonic()
    proc = subprocess.run(cmd, cwd=cwd, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    status = proc.returncode
    if node_tests and not status and not complete_node_run(proc.stdout):
        print('Expected a nonempty Node suite with every test passing.', file=sys.stderr)
        status = 1
    if status or label == 'Go':
        print(proc.stdout, end='', flush=True)
    print(f'{label:<24} {time.monotonic()-start:.2f}s', flush=True)
    return status


def together(tasks):
    with ThreadPoolExecutor(max_workers=1 if os.getenv('FLINT_TEST_SERIAL') == '1' else len(tasks)) as pool:
        codes = list(pool.map(lambda fn: fn(), tasks))
    return int(any(codes))


def source_tests(ui):
    return sorted(str(p.relative_to(ui)) for p in (ui / 'tools').glob('*.test.ts')
                  if p.name[:-len('.test.ts')] not in PACKAGED)


def ui_suite(ui=UI):
    ensure_unfiltered_node(os.environ)
    tests = source_tests(ui)
    if not tests:
        raise SystemExit('No UI unit tests found')
    cache = ui / 'node_modules/.cache'
    stamp = cache / 'flint-fast.json'
    node = subprocess.check_output(['node', '-p', 'process.execPath+" "+process.version'], text=True)
    key = fingerprint(ui, node, tests)
    if stamp.is_file() and stamp.read_text() == key:
        print(f'UI ({len(tests)} files) + TypeScript   cached', flush=True)
        return 0
    status = together([
        lambda: timed('TypeScript', [os.getenv('NPM', 'npm'), 'run', 'typecheck:fast'], ui),
        lambda: timed(f'UI ({len(tests)} files)', ['node', '--test', '--test-isolation=none',
                                                  '--test-reporter=tap', *tests], ui, node_tests=True),
    ])
    if not status and fingerprint(ui, node, source_tests(ui)) == key:
        cache.mkdir(exist_ok=True)
        with tempfile.NamedTemporaryFile('w', dir=cache, delete=False) as stream:
            stream.write(key)
        os.replace(stream.name, stamp)
    return status


def main():
    start = time.monotonic()
    if len(sys.argv) == 1:
        ensure_unfiltered_node(os.environ)  # Fail before starting the concurrent Go build.
    tasks = {'go': lambda: timed('Go', [sys.executable, '-B', 'scripts/test-fast.py']), 'ui': ui_suite}
    status = together([tasks[sys.argv[1]]] if len(sys.argv) > 1 else list(tasks.values()))
    print(f'{"FAIL" if status else "PASS"} · {time.monotonic()-start:.2f}s', flush=True)
    return status


if __name__ == '__main__':
    raise SystemExit(main())
