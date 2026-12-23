"""Run independent Playwright browser invocations concurrently with isolated ports and logs."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import os
from pathlib import Path
import re
import socket
import subprocess
import sys

from fixture_env import fixture_environment

ROOT = Path(__file__).resolve().parents[1]
WEB = ROOT / 'examples/starter/web'
INVITATION = 'owner opens the configured invitation form from the directory'
DIAGNOSTICS = 'server details follow diagnostics permission for '
REQUIRED = {(client, spec, title) for client in ('react', 'vue') for spec, title in (
    ('accounts', INVITATION), ('feedback', DIAGNOSTICS + 'admin@example.test'),
    ('feedback', DIAGNOSTICS + 'editor@example.test'),
)}


def passed_cases(log):
    return re.findall(r'^[ \t]*✓[ \t]+\d+ \[([^\]\n]+)\] › tests/(.+?)\.spec\.js:\d+:\d+ › (.+) \([\d.]+[ms]+\)$',
                      log, re.M)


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


def run_group(cases, env, required=None):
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
    for (suffix, _, _), (code, out) in zip(cases, results):
        print('Browser profile', suffix)
        if out:
            sys.stdout.write(out)
            if not out.endswith('\n'):
                sys.stdout.write('\n')
        sys.stdout.flush()
        if code:
            rc = code
    if required:
        passed = set().union(*(passed_cases(log) for _, log in results))
        if required - passed:
            for client, spec, title in sorted(required - passed):
                print(f'Missing required pass: [{client}] {spec}: {title}', file=sys.stderr)
            return 1
    return rc


def required_profiles():
    env = fixture_environment('NPM', 'FLINT_TEST_STARTER_BIN', 'FLINT_TEST_FIXTURE_BIN', 'FLINT_TEST_SERIAL',
                              'FLINT_CHECK_PROFILE')
    # Invitation jobs stay in each server's private SQLite queue. Reserve a
    # non-listening loopback port so even a synchronous bug cannot deliver mail.
    with socket.socket() as sink:
        sink.bind(('127.0.0.1', 0))
        address = f'127.0.0.1:{sink.getsockname()[1]}'
        cases = [
            ('diagnostics', dict(FLINT_TEST_AUDIT_FAILURE='true', FLINT_DIAGNOSTICS='true',
                                 FLINT_TEST_SKIP_APPEARANCE='1'),
             ['--reporter=list', 'feedback.spec.js', '--grep', DIAGNOSTICS]),
            ('invitations', dict(FLINT_TEST_INDEPENDENT_AUTH='1', FLINT_ADMIN_INVITATIONS='true',
                                 FLINT_AUTH_MAILER='mailpit', FLINT_AUTH_MAILPIT_ADDR=address,
                                 WORKFLOW_STORE='database', QUEUE_CONNECTION='database'),
             ['--reporter=list', 'accounts.spec.js', '--grep', INVITATION]),
        ]
        return run_group(cases, env, REQUIRED)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('suite', choices=('standard', 'translations', 'required'))
    args = parser.parse_args()
    if args.suite == 'required':
        return required_profiles()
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
