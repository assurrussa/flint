"""Source discovery, local success stamps and the full-suite boundary."""
import os
from pathlib import Path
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
            self.assertNotIn(key, check_all.stage_env({key: 'test'}, 'test', self.ui, set()))


if __name__ == '__main__':
    unittest.main()
