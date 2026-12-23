"""Run independent Playwright browser invocations concurrently with isolated ports and logs."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import socket
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / 'examples/starter/web'


def allocate_ports(count):
    ports = []
    sockets = []
    try:
        for _ in range(count):
            sock = socket.socket()
            sock.bind(('127.0.0.1', 0))
            sockets.append(sock)
            ports.append(str(sock.getsockname()[1]))
    finally:
        for sock in sockets:
            sock.close()
    return ports


def run_group(cases, env):
    serial = env.get('FLINT_TEST_SERIAL') == '1' or len(cases) <= 1
    npm = env.get('NPM', 'npm')
    base_profile = env.get('FLINT_CHECK_PROFILE', '')
    ports = allocate_ports(len(cases) * 2)

    def invoke(item):
        index, (suffix, extra_env, extra_args) = item
        child = dict(env)
        child.update(extra_env)
        child['FLINT_REACT_PORT'] = ports[index * 2]
        child['FLINT_VUE_PORT'] = ports[index * 2 + 1]
        if base_profile:
            child['FLINT_CHECK_PROFILE'] = f'{base_profile}_{suffix}'
        else:
            child['FLINT_CHECK_PROFILE'] = f'parallel_{os.getpid()}_{suffix}'
        cmd = [npm, '--prefix', str(WEB), 'run', 'test:browser']
        if extra_args:
            cmd += ['--', *extra_args]
        proc = subprocess.run(cmd, cwd=ROOT, env=child, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
        return proc.returncode, proc.stdout

    indexed = list(enumerate(cases))
    if serial:
        results = [invoke(item) for item in indexed]
    else:
        with ThreadPoolExecutor(max_workers=len(cases)) as pool:
            results = list(pool.map(invoke, indexed))

    rc = 0
    for code, out in results:
        if out:
            sys.stdout.write(out)
            if not out.endswith('\n'):
                sys.stdout.write('\n')
        sys.stdout.flush()
        if code:
            rc = code
    return rc


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('suite', choices=('standard', 'translations'))
    args = parser.parse_args()
    env = dict(os.environ)
    if args.suite == 'standard':
        cases = [
            ('main', {'FLINT_TEST_INDEPENDENT_AUTH': '0', 'FLINT_INDEPENDENT_AUTH': 'false',
                      'FLINT_TEST_SKIP_APPEARANCE': '1'}, []),
            ('appearance', {'FLINT_TEST_INDEPENDENT_AUTH': '0', 'FLINT_INDEPENDENT_AUTH': 'false',
                            'FLINT_TEST_APPEARANCE_ONLY': '1'}, []),
        ]
    else:
        cases = [
            (rule, {'FLINT_TEST_SECTIONS': 'sqlite', 'FLINT_TEST_MANUAL_TRANSLATIONS': '1',
                    'FLINT_TEST_TRANSLATION_RULE': rule}, ['--grep', 'manual translations without AI'])
            for rule in ('fallback', 'missing', 'required')
        ]
    return run_group(cases, env)


if __name__ == '__main__':
    raise SystemExit(main())
