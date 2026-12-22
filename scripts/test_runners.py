"""Prevent false positives when sharing builds or batching package tests."""
import json
import os
from pathlib import Path
import runpy
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from release_modules import CORE


class RunnerTest(unittest.TestCase):
    def test_named_pass_required_in_each_package(self):
        check = runpy.run_path(str(Path(__file__).with_name('test-fast.py')))['check']
        packages = {Path('a'): ('TestA',), Path('b'): ('TestB',)}
        passed = dict(Package=CORE + '/a', Test='TestA', Action='pass')
        second = dict(Package=CORE + '/b', Test='TestB', Action='pass')
        for events, missing in [
            ([passed], '/b.TestB'),
            ([passed, dict(second, Package=CORE + '/a')], '/b.TestB'),
            ([passed, second, dict(second, Test='TestB/child', Action='skip')], '/b.TestB/child'),
        ]:
            with self.subTest(events=events), patch('subprocess.run') as run:
                run.return_value = subprocess.CompletedProcess([], 0, '\n'.join(map(json.dumps, events)))
                with self.assertRaisesRegex(SystemExit, missing):
                    check(Path('.'), packages, {})

    def test_server_requires_fresh_sql_check_and_successful_seed(self):
        server = Path(__file__).resolve().parents[1] / 'examples/starter/web/test-server.sh'
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            calls = root / 'calls'

            def script(name, body):
                path = root / name
                path.write_text('#!/bin/sh\necho "$0 $*" >> "$CALLS"\n' + body + '\n')
                path.chmod(0o700)
                return str(path)

            env = dict(PATH=folder + os.pathsep + os.environ['PATH'], TMPDIR=folder, CALLS=str(calls),
                       FLINT_TEST_STARTER_BIN=script('app', 'exit 0'), FLINT_TEST_ADMIN_DIRECTORY='1',
                       FLINT_TEST_SQL_FIXTURE='FLINT_TEST_SECTIONS_REACT_MYSQL_URL',
                       FLINT_TEST_SECTIONS_REACT_MYSQL_URL='unused', FLINT_TEST_PORT='1')
            script('go', 'echo "--- SKIP: TestCheckBrowserDatabase (0.00s)"')
            env['FLINT_TEST_FIXTURE_BIN'] = script('seed', 'exit 0')
            result = subprocess.run(['sh', server], cwd=root, env=env, capture_output=True, text=True)
            self.assertNotEqual(result.returncode, 0)
            self.assertIn('TestCheckBrowserDatabase did not pass', result.stderr)
            self.assertIn('/go test -count=1', calls.read_text())
            self.assertNotIn('migrate', calls.read_text())

            del env['FLINT_TEST_SQL_FIXTURE']
            name = 'TestSeedAdministratorDirectoryBrowserFixture'
            for message, status in [('', 0), ('SKIP', 0), ('PASS', 1)]:
                with self.subTest(message=message, status=status):
                    script('seed', f'echo "--- {message}: {name} (0.00s)"\nexit {status}')
                    result = subprocess.run(['sh', server], cwd=root, env=env, capture_output=True, text=True)
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn(f'{name} did not pass', result.stderr)
                    self.assertIn(f'-test.run=^{name}$', calls.read_text())
                    self.assertNotIn('serve --host', calls.read_text())


if __name__ == '__main__':
    unittest.main()
