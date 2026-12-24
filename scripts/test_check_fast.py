"""Source discovery, local success stamps and the full-suite boundary."""
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

import check_all
import check_fast


class DevelopmentChecks(unittest.TestCase):
    def setUp(self):
        work = tempfile.TemporaryDirectory()
        self.addCleanup(work.cleanup)
        self.ui = Path(work.name) / 'ui'
        for file in ('src/client.ts', 'tools/new.test.ts', 'node_modules/library/index.js', 'package-lock.json'):
            path = self.ui / file
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text('initial')

    def test_ui_cache_only_reuses_success_for_identical_inputs(self):
        with patch('check_fast.subprocess.check_output', return_value='node24'), \
                patch('check_fast.timed', return_value=1) as call, patch('builtins.print'):
            self.assertNotEqual(check_fast.ui_suite(self.ui), 0)
            self.assertFalse((self.ui / 'node_modules/.cache/flint-fast.json').exists())
            call.return_value = 0
            self.assertEqual(check_fast.ui_suite(self.ui), 0)
            self.assertEqual(check_fast.ui_suite(self.ui), 0)
            self.assertEqual(call.call_count, 4)
            for file in ('src/client.ts', 'package-lock.json', 'tools/more.test.ts', 'node_modules/library/index.js'):
                (self.ui / file).write_text('changed')
                call.reset_mock()
                self.assertEqual(check_fast.ui_suite(self.ui), 0)
                self.assertEqual(call.call_count, 2)
            self.assertIn('tools/more.test.ts', [s for c in call.call_args_list for s in c.args[1]])

    def test_ui_cache_tracks_npm_and_script_environment(self):
        with patch('check_fast.subprocess.check_output', return_value='node24'), \
                patch('check_fast.timed', return_value=0) as call, patch('builtins.print'), \
                patch.dict(os.environ, {}, clear=True):
            self.assertEqual(check_fast.ui_suite(self.ui), 0)
            for key in ('NPM', 'PATH', 'npm_config_script_shell', 'NPM_CONFIG_SCRIPT_SHELL',
                        'npm_config_node_options'):
                os.environ[key] = '--no-warnings' if key == 'npm_config_node_options' else '/changed'
                call.reset_mock()
                self.assertEqual(check_fast.ui_suite(self.ui), 0)
                self.assertEqual(check_fast.ui_suite(self.ui), 0)
                self.assertEqual(call.call_count, 2, key)

    def test_node_filters_are_rejected_before_reading_a_success_stamp(self):
        for key in ('NODE_OPTIONS', 'NPM_CONFIG_NODE_OPTIONS', 'npm_config_node_options'):
            for value in ('--test-name-pattern=secret', '--test-skip-pattern secret', '--test_only',
                          '--test-shard=1/2', '--test-rerun-failures=secret',
                          '--no-warnings "--experimental-test-tag-filter=secret"',
                          r'--title=flint\ --test-name-pattern=secret',
                          r'--test-sk"i\p-pa"ttern=secret', r'"--test-\only"',
                          """--title='case --test-na"me-pa"ttern=secret --title=label'"""):
                with self.subTest(key=key, value=value), patch.dict(os.environ, {key: value}, clear=True), \
                        patch('check_fast.subprocess.check_output') as node:
                    with self.assertRaisesRegex(SystemExit, key) as error:
                        check_fast.ui_suite(self.ui)
                    self.assertNotIn('secret', str(error.exception))
                    node.assert_not_called()
        check_fast.ensure_unfiltered_node({'NODE_OPTIONS': '--max-old-space-size=4096 --no-warnings'})

    def test_full_ui_rejects_effective_options_from_npm(self):
        # The npm script can receive options from a user .npmrc after Python's preflight.
        for incremental in ('0', '1'):
            for options in ('--test-name-pattern=no_such_test',
                            r'--test-sk"i\p-pa"ttern=Unicode', r'"--test-\only"',
                            """--title='case --test-na"me-pa"ttern=Unicode --title=label'"""):
                env = dict(os.environ, NODE_OPTIONS=options, FLINT_UI_INCREMENTAL_TS=incremental)
                proc = subprocess.run(['node', 'ui/tools/check.mjs'], cwd=check_fast.ROOT, env=env,
                                      text=True, capture_output=True)
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn('NODE_OPTIONS can change test selection', proc.stderr)

    def test_zero_exit_requires_complete_nonempty_node_summary_before_caching(self):
        passed = '# tests 541\n# pass 541\n# fail 0\n# cancelled 0\n# skipped 0\n# todo 0\n'
        invalid = ['', passed.replace('541', '0'), passed.replace('541', '540'), passed.replace('# pass 541', '# pass 540'),
                   passed + passed, *(passed.replace(f'# {key} 0', f'# {key} 1')
                                      for key in ('fail', 'cancelled', 'skipped', 'todo'))]
        with patch('check_fast.subprocess.check_output', return_value='node24'), \
                patch('check_fast.subprocess.run') as run, patch('builtins.print'):
            for summary in invalid:
                run.return_value = subprocess.CompletedProcess([], 0, summary)
                self.assertNotEqual(check_fast.ui_suite(self.ui), 0, summary)
                self.assertFalse((self.ui / 'node_modules/.cache/flint-fast.json').exists())
            run.return_value = subprocess.CompletedProcess([], 0, passed)
            self.assertEqual(check_fast.ui_suite(self.ui), 0)
            self.assertTrue((self.ui / 'node_modules/.cache/flint-fast.json').exists())

    def test_full_node_summary_requires_all_reviewed_tests(self):
        passed = 'ℹ tests 564\nℹ suites 0\nℹ pass 564\nℹ fail 0\nℹ cancelled 0\nℹ skipped 0\nℹ todo 0\n'
        self.assertEqual(check_fast.full_ui_count(passed), 564)
        colored = '\n'.join(f'\x1b[34m{line}\x1b[39m' for line in passed.splitlines())
        self.assertEqual(check_fast.full_ui_count(colored), 564)
        self.assertEqual(check_fast.full_ui_count(passed.replace('564', '565')), 565)
        for invalid in (passed.replace('564', '563'), passed.replace('tests 564', 'tests 565'),
                        passed + passed, passed.replace('ℹ todo 0\n', ''),
                        *(passed.replace(f'{key} 0', f'{key} 1')
                          for key in ('skipped', 'fail', 'todo', 'cancelled'))):
            self.assertEqual(check_fast.full_ui_count(invalid), 0)

    def test_full_ui_entry_point_requires_success_and_a_complete_summary(self):
        good = 'ℹ tests 564\nℹ pass 564\nℹ fail 0\nℹ cancelled 0\nℹ skipped 0\nℹ todo 0\n'
        skipped = good.replace('pass 564', 'pass 563').replace('skipped 0', 'skipped 1')
        with patch('check_fast.subprocess.run') as run, patch('builtins.print'):
            for status, output in ((0, ''), (0, skipped), (0, good.replace('564', '563')), (1, good)):
                run.return_value = subprocess.CompletedProcess([], status, output)
                self.assertNotEqual(check_fast.full_ui_suite(), 0)
            run.return_value = subprocess.CompletedProcess([], 0, good)
            self.assertEqual(check_fast.full_ui_suite(), 0)

    def test_new_test_between_discovery_and_hashing_cannot_seed_cache(self):
        def add_test(*args, **kwargs):
            (self.ui / 'tools/late.test.ts').write_text('late')
            return 'node24'

        with patch('check_fast.subprocess.check_output', side_effect=add_test), \
                patch('check_fast.timed', return_value=0) as call, patch('builtins.print'):
            self.assertEqual(check_fast.ui_suite(self.ui), 0)
            self.assertFalse((self.ui / 'node_modules/.cache/flint-fast.json').exists())
            call.reset_mock()
            self.assertEqual(check_fast.ui_suite(self.ui), 0)
            self.assertIn('tools/late.test.ts', [s for c in call.call_args_list for s in c.args[1]])

    def test_changing_inputs_during_execution_cannot_seed_cache(self):
        with patch('check_fast.subprocess.check_output', return_value='node24'), \
                patch('check_fast.together', return_value=0), \
                patch('check_fast.fingerprint', side_effect=['before', 'after']):
            check_fast.ui_suite(self.ui)
            self.assertFalse((self.ui / 'node_modules/.cache/flint-fast.json').exists())

    def test_release_includes_each_shared_stage_once_and_all_external_installations(self):
        def stages(sql):
            return [job for batch in check_all.plan(sql, sql) for job in batch]
        ordinary, full = stages(False), stages(True)
        self.assertEqual(len(set(full)), len(full))
        self.assertEqual(len(set(ordinary)), len(ordinary))
        self.assertTrue(set(ordinary) <= set(full))
        self.assertIn('test', ordinary)
        self.assertIn('check-browser-REQUIRED', ordinary)
        self.assertEqual(set(full) - set(ordinary), {
            'check-go-sql-fixtures', 'test-integration-db', 'check-browser-VIDEO',
            'test-clean-consumer', 'test-packaged-ui', 'test-backoffice', 'test-upload-consumer',
        })
        private = {'FLINT_CHECK_SHARE': 'private', 'FLINT_REPORT_DIR': 'data', 'FLINT_CHECK_WEB_BUILT': '1'}
        self.assertEqual(check_all.stage_env(private, 'check-runners', self.ui, set()), {})
        key = 'FLINT_TEST_POSTGRES_URL'
        with patch.dict(os.environ, {key: 'host'}):
            for stage in ('test', 'test-orders'):
                self.assertNotIn(key, check_all.stage_env({key: 'test'}, stage, self.ui, set()))


if __name__ == '__main__':
    unittest.main()
