"""One warm development loop. Full checks never read this UI success stamp."""
from concurrent.futures import ThreadPoolExecutor
import hashlib
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time

ROOT = Path(__file__).resolve().parents[1]
UI = ROOT / 'ui'
# These suites open built archives or check the output of Vite. All new
# *.test.ts files enter the source suite by default and every file runs in check.
PACKAGED = {'api-contract', 'buildAssets', 'codeSplitCssLayers', 'sdkIdentity'}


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
    digest.update(json.dumps([str(ui), node, tests, {k: v for k, v in sorted(os.environ.items())
                                             if k.startswith(('NODE_', 'FLINT_SDK_', 'LC_'))
                                             or k in ('TZ', 'LANG', 'CI')}]).encode())
    for path in ui_inputs(ui):
        digest.update(str(path.relative_to(ui) if path.is_relative_to(ui) else path).encode() + b'\0')
        digest.update(hashlib.sha256(path.read_bytes()).digest())
    return digest.hexdigest()


def timed(label, cmd, cwd=ROOT):
    start = time.monotonic()
    proc = subprocess.run(cmd, cwd=cwd, text=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    if proc.returncode or label == 'Go':
        print(proc.stdout, end='', flush=True)
    print(f'{label:<24} {time.monotonic()-start:.2f}s', flush=True)
    return proc.returncode


def together(tasks):
    with ThreadPoolExecutor(max_workers=1 if os.getenv('FLINT_TEST_SERIAL') == '1' else len(tasks)) as pool:
        codes = list(pool.map(lambda fn: fn(), tasks))
    return int(any(codes))


def source_tests(ui):
    return sorted(str(p.relative_to(ui)) for p in (ui / 'tools').glob('*.test.ts')
                  if p.name[:-len('.test.ts')] not in PACKAGED)


def ui_suite(ui=UI):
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
        lambda: timed(f'UI ({len(tests)} files)', ['node', '--test', '--test-isolation=none', '--test-reporter=spec', *tests], ui),
    ])
    if not status and fingerprint(ui, node, source_tests(ui)) == key:
        cache.mkdir(exist_ok=True)
        with tempfile.NamedTemporaryFile('w', dir=cache, delete=False) as stream:
            stream.write(key)
        os.replace(stream.name, stamp)
    return status


def main():
    start = time.monotonic()
    tasks = {'go': lambda: timed('Go', [sys.executable, '-B', 'scripts/test-fast.py']), 'ui': ui_suite}
    status = together([tasks[sys.argv[1]]] if len(sys.argv) > 1 else list(tasks.values()))
    print(f'{"FAIL" if status else "PASS"} · {time.monotonic()-start:.2f}s', flush=True)
    return status


if __name__ == '__main__':
    raise SystemExit(main())
