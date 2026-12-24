"""Check the fast Go summary against the terminal events from go test -json."""
import json
from pathlib import Path
import runpy
import subprocess
import unittest
from unittest.mock import patch


check = runpy.run_path(str(Path(__file__).with_name('test-fast.py')))['check']


class FastGoCounts(unittest.TestCase):
    def result(self, *tests):
        events = []
        packages = set()
        for package, name, action in tests:
            packages.add(package)
            if action == 'full':
                events.append(dict(Package=package, Test=name, Action='output',
                                   Output='    fixture_test.go:42: full suite\n'))
                action = 'skip'
            events.append(dict(Package=package, Test=name, Action=action))
        for package in sorted(packages):
            events.append(dict(Package=package, Action='pass'))
        result = subprocess.CompletedProcess([], 0, '\n'.join(map(json.dumps, events)))
        with patch('subprocess.run', return_value=result):
            return check('.', sorted(packages), {})

    def test_all_skipped_children_do_not_pass_an_empty_module(self):
        status, log = self.result(('analytics', 'TestSiteAccess/react', 'full'),
                                  ('analytics', 'TestSiteAccess/vue', 'full'),
                                  ('analytics', 'TestSiteAccess', 'pass'))
        self.assertNotEqual(status, 0)
        self.assertIn('no successful tests', log)

    def test_nested_skips_do_not_count_parents_or_hide_another_package(self):
        status, log = self.result(('a', 'TestAccess/group/react', 'full'),
                                  ('a', 'TestAccess/group', 'pass'),
                                  ('a', 'TestAccess/vue/private', 'full'),
                                  ('a', 'TestAccess', 'pass'),
                                  ('b', 'TestAccess', 'pass'))
        self.assertEqual(status, 0, log)
        self.assertIn(' 1 passed', log)

    def test_mixed_branches_count_once_per_top_level_test(self):
        status, log = self.result(('pkg', 'TestAccess/react', 'full'),
                                  ('pkg', 'TestAccess/vue/owner', 'pass'),
                                  ('pkg', 'TestAccess/vue/editor', 'pass'),
                                  ('pkg', 'TestAccess/vue', 'pass'),
                                  ('pkg', 'TestAccess', 'pass'),
                                  ('pkg', 'TestOther', 'pass'))
        self.assertEqual(status, 0, log)
        self.assertIn(' 2 passed', log)

    def test_unexpected_skip_still_fails_a_mixed_group(self):
        status, log = self.result(('pkg', 'TestAccess/react', 'skip'),
                                  ('pkg', 'TestAccess/vue', 'pass'),
                                  ('pkg', 'TestAccess', 'pass'))
        self.assertNotEqual(status, 0)
        self.assertIn('pkg.TestAccess/react', log)


if __name__ == '__main__':
    unittest.main()
