"""Prevent false positives when sharing builds or batching package tests."""
import hashlib
import io
import json
import os
from pathlib import Path
import runpy
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch

import check_all
import go_modules
import install_golangci_lint
import parallel_browser
from release_modules import CORE


class RunnerTest(unittest.TestCase):
    def test_orders_require_both_clients_once_in_both_matrices(self):
        for sql in (False, True):
            stages = [stage for batch in check_all.plan(sql, sql) for stage in batch]
            self.assertEqual(stages.count('test-orders'), 1)
        parent = '--- PASS: TestOrders (0.10s)\n'
        react = '    --- PASS: TestOrders/react (0.05s)\n'
        vue = '    --- PASS: TestOrders/vue (0.05s)\n'
        self.assertTrue(check_all.orders_passed(parent + vue + react))
        for log in (parent, parent + react, react + vue.replace('PASS', 'SKIP'), react + vue + react):
            self.assertFalse(check_all.orders_passed(log))

    def test_diagnostics_and_invitations_require_six_passes_in_both_gates(self):
        for sql in (False, True):
            self.assertIn('check-browser-REQUIRED', check_all.plan(sql=sql, video=sql)[-1])
        reports = []
        for spec in ('feedback', 'accounts'):
            reports.append('\n'.join(f'  ✓  1 [{client}] › tests/{case}.spec.js:1:1 › {title} (1s)'
                                     for client, case, title in parallel_browser.REQUIRED if case == spec))
        self.assertEqual(sum(len(log.splitlines()) for log in reports), 6)
        with patch.dict(os.environ, FLINT_TEST_SERIAL='1', FLINT_TEST_CLIENTS='vue',
                        FLINT_AUTH_MAILPIT_ADDR='127.0.0.1:9999', FLINT_AUTH_MAILER='resend'), \
                patch('parallel_browser.allocate_ports', return_value=['1', '2', '3', '4']), \
                patch('parallel_browser.socket.socket') as sock, \
                patch('parallel_browser.subprocess.run') as run, patch('sys.stdout'), patch('sys.stderr'):
            sink = sock.return_value.__enter__.return_value
            sink.getsockname.return_value = ('127.0.0.1', 12222)
            for missing in (False, True):
                run.side_effect = [subprocess.CompletedProcess([], 0, log.replace('✓', '-', 1) if missing else log)
                                   for log in reports]
                self.assertEqual(parallel_browser.required_profiles(), int(missing))
                diagnostics, invites = [call.kwargs['env'] for call in run.call_args_list[-2:]]
                self.assertNotIn('FLINT_TEST_CLIENTS', diagnostics)
                self.assertEqual(diagnostics['FLINT_TEST_AUDIT_FAILURE'], 'true')
                self.assertEqual(diagnostics['FLINT_DIAGNOSTICS'], 'true')
                self.assertEqual(invites['FLINT_ADMIN_INVITATIONS'], 'true')
                self.assertEqual(invites['QUEUE_CONNECTION'], 'database')
                self.assertEqual(invites['WORKFLOW_STORE'], 'database')
                self.assertEqual(invites['FLINT_AUTH_MAILER'], 'mailpit')
                self.assertEqual(invites['FLINT_AUTH_MAILPIT_ADDR'], '127.0.0.1:12222')
                sink.bind.assert_called_with(('127.0.0.1', 0))
                sink.listen.assert_not_called()

    def test_browser_writers_cannot_share_a_database_with_another_suite(self):
        first = 'FLINT_TEST_SECTIONS_REACT_POSTGRES_URL'
        for other in ('FLINT_TEST_ACTION_FORMS_VUE_POSTGRES_URL', 'FLINT_TEST_GRID_POSTGRES_URL'):
            env = {first: 'postgres://one:private@localhost/example?sslmode=disable',
                   other: 'postgresql://two@127.0.0.1:5432/example'}
            with self.subTest(other=other), self.assertRaises(SystemExit) as error:
                check_all.check_sql_isolation(env)
            self.assertIn(other, str(error.exception))
            self.assertNotIn('private', str(error.exception))
            env[other] += '_separate'
            check_all.check_sql_isolation(env)

    def test_stage_isolation(self):
        ports = set()
        base = {'FLINT_REACT_PORT': '1'}
        rows = [check_all.stage_env(base, name, Path('/work'), ports)
                for name in ('check-browser-STANDARD', 'check-browser-POSTS', 'test-clean-consumer', 'test-packaged-ui')]
        self.assertEqual(len({env[key] for env in rows for key in check_all.PORTS}), 12)
        self.assertEqual(len({env['FLINT_CHECK_PROFILE'] for env in rows}), 4)
        self.assertEqual(rows[0]['FLINT_TEST_FIXTURE_BIN'], rows[1]['FLINT_TEST_FIXTURE_BIN'])
        self.assertNotIn('FLINT_TEST_FIXTURE_BIN', rows[2])
        self.assertNotIn('FLINT_TEST_FIXTURE_BIN', rows[3])
        self.assertFalse(check_all.runnable('test-datagrid', ['test-panel-request']))
        self.assertEqual(check_all.concurrency(dict(FLINT_TEST_SERIAL='1', FLINT_CHECK_JOBS='4')), 1)
        self.assertRaises(SystemExit, check_all.concurrency, dict(FLINT_CHECK_JOBS='0'))

    def test_full_matrices_own_browser_selection_even_for_make_overrides(self):
        env = dict(FLINT_TEST_SERIAL='1', FLINT_TEST_CLIENTS='vue', FLINT_TEST_DOCS='1',
                   FLINT_TEST_SKIP_APPEARANCE='1', FLINT_TEST_WIZARD='draft', FLINT_TEST_STOCK_DIST='other',
                   FLINT_TEST_STARTER_BIN='old', MAKEFLAGS=' -- FLINT_TEST_CLIENTS=vue',
                   MAKEOVERRIDES='FLINT_TEST_CLIENTS=vue', FLINT_TEST_REDIS_SOCKET='socket',
                   FLINT_TEST_SECTIONS_REACT_MYSQL_URL='fixture',
                   FLINT_MODULES='examples/health', FLINT_UI_INCREMENTAL_TS='1')
        for sql in (False, True):
            with patch.dict(os.environ, env), patch('check_all.run_batch', return_value=True) as run:
                check_all.main(sql)
                for call in run.call_args_list:
                    child = call.args[1]
                    for key, value in env.items():
                        if key in ('FLINT_TEST_REDIS_SOCKET', 'FLINT_TEST_SECTIONS_REACT_MYSQL_URL', 'FLINT_TEST_SERIAL'):
                            self.assertEqual(child[key], value)
                        else:
                            self.assertNotIn(key, child)

    def test_docker_flag_requires_sql_and_injects_disposable_fixtures(self):
        with self.assertRaisesRegex(SystemExit, '--docker requires --sql'):
            check_all.main(sql=False, docker=True)
        from contextlib import contextmanager
        seen = {}

        @contextmanager
        def fake_databases():
            yield {'FLINT_TEST_POSTGRES_URL': 'postgres://u@127.0.0.1:5432/db0'}

        def fake_batch(names, env, *_args):
            seen.update(env)
            return True

        with patch('release_fixtures.databases', fake_databases), \
                patch('check_all.run_batch', side_effect=fake_batch), \
                patch('check_all.plan', return_value=[['check-runners']]):
            check_all.main(sql=True, docker=True)
        self.assertEqual(seen.get('FLINT_TEST_POSTGRES_URL'), 'postgres://u@127.0.0.1:5432/db0')
        self.assertEqual(seen.get('FLINT_CHECK_VIDEO'), '1')

    def test_failed_preflight_blocks_build_and_parallel_failure_survives(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            fake = root / 'make'
            fake.write_text('''#!/bin/sh
echo "$2" >> "$0.calls"
if [ "$2" = test-orders ]; then
    echo "--- PASS: TestOrders/react (0.1s)"
    echo "--- PASS: TestOrders/vue (0.1s)"
elif [ "$2" = test-ui ]; then
    printf '%s\\n' "ℹ tests 564" "ℹ pass 564" "ℹ fail 0" "ℹ cancelled 0" "ℹ skipped 0" "ℹ todo 0"
fi
test "$2" != "$FAIL_TARGET"
''')
            fake.chmod(0o700)
            env = dict(PATH=folder + os.pathsep + os.environ['PATH'], FLINT_REPORT_DIR=folder,
                       FLINT_CHECK_JOBS='3', FAIL_TARGET='check-go-sql-fixtures')
            run = [sys.executable, '-B', check_all.__file__, '--sql']
            preflight, build, stages = check_all.plan(sql=True, video=True)
            self.assertNotEqual(subprocess.run(run, env=env, capture_output=True).returncode, 0)
            self.assertCountEqual((root / 'make.calls').read_text().splitlines(), preflight)
            (root / 'make.calls').write_text('')
            env['FAIL_TARGET'] = 'check-browser-POSTS'
            self.assertNotEqual(subprocess.run(run, env=env, capture_output=True).returncode, 0)
            calls = (root / 'make.calls').read_text().splitlines()
            self.assertCountEqual(calls, preflight + build + stages)
            self.assertEqual(calls[len(preflight)], 'check-starter')
            report = json.loads((root / 'check-all-timings.json').read_text())
            self.assertEqual(report['stages']['check-browser-POSTS']['status'], 'fail')
            self.assertEqual(report['stages']['check-browser-VIDEO']['status'], 'pass')
            self.assertEqual(report['stages']['test-ui']['status'], 'pass')

    def test_go_suites_reject_ambient_test_filters(self):
        for flags in ('-run=TestSmoke', '--skip=.', '-short', '-tags=flintfast', '-test.list=.*', '-exec=/bin/true', '-c', '-n', '--n=true'):
            with self.subTest(flags=flags), patch('subprocess.check_output', return_value=flags) as query:
                with self.assertRaisesRegex(SystemExit, 'GOFLAGS'):
                    go_modules.ensure_unfiltered({})
                self.assertEqual(query.call_args.args[0][-2:], ['env', 'GOFLAGS'])
        with patch('subprocess.check_output', return_value='-mod=readonly -trimpath'):
            go_modules.ensure_unfiltered({})

    def test_go_flags_follow_go_quoting_even_without_separating_spaces(self):
        env = dict(os.environ, GOENV='off', GOTOOLCHAIN='local', GOPROXY='off')
        for flags in ("-n", "'-trimpath'-n", "'-trimpath'-skip=TestOrderListProfile", '"-trimpath""--test.run=TestSmoke"',
                      r'-ldflags=-s\ -skip=TestSmoke', '"-trimpath'):
            with self.subTest(flags=flags), self.assertRaisesRegex(SystemExit, 'GOFLAGS'):
                go_modules.ensure_unfiltered(dict(env, GOFLAGS=flags))
        # Go only treats a quote at the start of a field as special.
        for flags in ("'-ldflags=-s -w'\t-trimpath", '"-gcflags=all=-N -l"-mod=readonly',
                      "-ldflags=-X=main.title=O'Neil", "'-ldflags=-X main.title=foo -skip=literal'"):
            with self.subTest(flags=flags):
                go_modules.ensure_unfiltered(dict(env, GOFLAGS=flags))

    def test_fast_suite_discovers_new_packages_and_test_names(self):
        runner = runpy.run_path(str(Path(__file__).with_name('test-fast.py')))
        package = CORE + '/newpackage'
        with patch('subprocess.check_output', return_value=package + '\n' + CORE + '/e2etest\n'):
            self.assertEqual(runner['packages']('.', {}), [package])
        test = dict(Package=package, Test='TestNewUnit', Action='pass')
        done = dict(Package=package, Action='pass')
        with patch('subprocess.run') as run:
            run.return_value = subprocess.CompletedProcess([], 0, '\n'.join(map(json.dumps, [test, done])))
            status, log = runner['check']('.', [package], {})
            self.assertEqual(status, 0, log)
            command = run.call_args.args[0]
            self.assertIn('-short', command)
            self.assertNotIn('-count=1', command)
            self.assertNotIn('-run', command)
            self.assertIn(package, command)

    def test_fast_go_requires_package_results_and_classified_skips(self):
        check = runpy.run_path(str(Path(__file__).with_name('test-fast.py')))['check']
        first, second = CORE + '/a', CORE + '/b'
        passed = dict(Package=first, Test='TestA', Action='pass')
        finished = dict(Package=first, Action='pass')
        skipped = dict(Package=second, Test='TestB/child', Action='skip')
        other = dict(Package=second, Action='pass')
        reason = dict(skipped, Action='output', Output='    fixture_test.go:12: full suite\n')
        for events, status in [
            ([passed, finished], 1),
            ([passed, finished, skipped, other], 1),
            ([passed, finished, dict(reason, Package=first), skipped, other], 1),
            ([passed, finished, reason, skipped, other], 0),
            ([finished, other], 1),
        ]:
            with self.subTest(events=events), patch('subprocess.run') as run:
                run.return_value = subprocess.CompletedProcess([], 0, '\n'.join(map(json.dumps, events)))
                self.assertEqual(check('.', [first, second], {})[0], status)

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

    def test_go_modules_keeps_shared_db_packages_and_authhub_serial(self):
        self.assertEqual(go_modules.worker_count({'FLINT_TEST_SERIAL': '1'}), 1)
        self.assertGreaterEqual(go_modules.worker_count({}), 2)
        sample = '\n'.join([
            CORE,
            CORE + '/datagrid',
            CORE + '/e2etest',
            CORE + '/internal/adminauth',
            CORE + '/internal/rbacsql',
            CORE + '/internal/laravelmodel',
            CORE + '/internal/importing',
            CORE + '/internal/commands',
        ]) + '\n'
        with patch('subprocess.check_output', return_value=sample):
            shared, disjoint = go_modules.root_package_split()
        self.assertEqual(shared, list(go_modules.SHARED_DB_PACKAGES))
        self.assertEqual(disjoint, [CORE, CORE + '/datagrid', CORE + '/internal/commands'])
        self.assertEqual(go_modules.SHARED_DB_ADAPTER, 'integrations/authhub')

        order = []
        with patch('go_modules.root_package_split', return_value=(['s1'], ['d1'])), \
                patch('go_modules.run_step', side_effect=lambda cmd, cwd, env: (order.append(cmd), (0, 'ok\n'))[1]):
            rc = go_modules.cmd_test_integration_db({}, workers=2)
        self.assertEqual(rc, 0)
        shared_cmds = [c for c in order if 's1' in c or go_modules.SHARED_DB_ADAPTER in c]
        self.assertEqual(len(shared_cmds), 2)
        for cmd in shared_cmds:
            self.assertIn('-p=1', cmd)

    def test_selected_modules_preserves_canonical_order_and_rejects_invalid(self):
        self.assertEqual(go_modules.selected_modules({}), go_modules.CHECK_MODULES)
        self.assertEqual(
            go_modules.selected_modules({'FLINT_MODULES': 'examples/health, integrations/oidc, examples/health'}),
            ('integrations/oidc', 'examples/health'),
        )
        for bad in ('unknown/module', ' , '):
            with self.subTest(bad=bad), self.assertRaisesRegex(SystemExit, 'Invalid FLINT_MODULES'):
                go_modules.selected_modules({'FLINT_MODULES': bad})

    def test_install_golangci_lint_verifies_checksum_caches_and_falls_back(self):
        with tempfile.TemporaryDirectory() as folder:
            root = Path(folder)
            (root / 'go.mod').write_text('module example.com/test\n\ngo 1.27.5\n', encoding='utf-8')
            target = root / 'bin'
            bare = install_golangci_lint.PINNED_VERSION.lstrip('v')
            archive_name = f'golangci-lint-{bare}-linux-amd64'
            buf = io.BytesIO()
            with tarfile.open(fileobj=buf, mode='w:gz') as tf:
                payload = b'#!/bin/sh\necho "golangci-lint has version 2.15.0"\n'
                info = tarfile.TarInfo(f'{archive_name}/golangci-lint')
                info.size = len(payload)
                info.mode = 0o755
                tf.addfile(info, io.BytesIO(payload))
            data = buf.getvalue()
            good_sha = hashlib.sha256(data).hexdigest()

            class FakeResponse:
                def __enter__(self):
                    return self

                def __exit__(self, *_args):
                    return False

                def read(self):
                    return data

            with self.assertRaisesRegex(SystemExit, 'checksum mismatch'):
                install_golangci_lint.download_prebuilt(
                    install_golangci_lint.PINNED_VERSION, target, 'linux', 'amd64', '0' * 64,
                    urlopen=lambda *_args, **_kwargs: FakeResponse(),
                )
            self.assertFalse((target / 'golangci-lint').exists())

            install_golangci_lint.download_prebuilt(
                install_golangci_lint.PINNED_VERSION, target, 'linux', 'amd64', good_sha,
                urlopen=lambda *_args, **_kwargs: FakeResponse(),
            )
            binary = target / 'golangci-lint'
            self.assertTrue(binary.is_file())
            self.assertTrue(os.access(binary, os.X_OK))

            with patch('install_golangci_lint.has_matching_binary', return_value=True), \
                    patch('install_golangci_lint.download_prebuilt') as download, \
                    patch('install_golangci_lint.install_from_source') as source:
                mode = install_golangci_lint.install(
                    {'GOLANGCI_LINT_DIR': str(target), 'GOLANGCI_LINT_VERSION': install_golangci_lint.PINNED_VERSION},
                    root=root,
                )
            self.assertEqual(mode, 'cached')
            download.assert_not_called()
            source.assert_not_called()

            with patch('install_golangci_lint.has_matching_binary', return_value=False), \
                    patch('install_golangci_lint.detect_platform', return_value=('linux', 'amd64')), \
                    patch('install_golangci_lint.download_prebuilt') as download, \
                    patch('install_golangci_lint.install_from_source') as source:
                mode = install_golangci_lint.install(
                    {'GOLANGCI_LINT_DIR': str(target), 'GOLANGCI_LINT_VERSION': 'v2.99.0'},
                    root=root,
                )
                self.assertEqual(mode, 'source')
                source.assert_called_once()
                download.assert_not_called()

            (root / 'go.mod').write_text('module example.com/test\n\ngo 1.28.0\n', encoding='utf-8')
            with patch('install_golangci_lint.has_matching_binary', return_value=False), \
                    patch('install_golangci_lint.detect_platform', return_value=('linux', 'amd64')), \
                    patch('install_golangci_lint.download_prebuilt') as download, \
                    patch('install_golangci_lint.install_from_source') as source:
                mode = install_golangci_lint.install(
                    {'GOLANGCI_LINT_DIR': str(target), 'GOLANGCI_LINT_VERSION': install_golangci_lint.PINNED_VERSION},
                    root=root,
                )
                self.assertEqual(mode, 'source')
                source.assert_called_once()
                download.assert_not_called()

    def test_install_golangci_lint_uses_macos_ca_bundle_when_default_missing(self):
        empty_paths = type('Paths', (), {'cafile': None, 'capath': None})()
        with patch.object(install_golangci_lint.sys, 'platform', 'darwin'), \
                patch('install_golangci_lint.ssl.get_default_verify_paths', return_value=empty_paths), \
                patch('install_golangci_lint.ssl.create_default_context') as context:
            install_golangci_lint._ssl_context()
            context.assert_called_once_with(cafile='/etc/ssl/cert.pem')


if __name__ == '__main__':
    unittest.main()
