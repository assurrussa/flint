"""Regression checks for release failures and evidence filtering."""
import hashlib
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import release_check as gate
from release_evidence import Invalid, browser, coverage, upgrades, validate


class ReleaseTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.directory = Path(folder.name)
        self.rows = [dict(name=name, commit='a', status='pass', evidence=[name + '.json']) for name in gate.CHECKS]
        for row in self.rows:
            path = self.directory / row['evidence'][0]
            gate.write(path, dict(name=row['name'], commit='a', result={'count': 1}))
            row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()
        self.report = dict(commit='a', tree='tree', base='b', baseTag=None, tag=None, mode='local',
                           dirty=False, artifacts={'archive': 'abc'}, checks=self.rows)

    def test_required(self):
        gate.verify_files(self.report, self.directory)
        for status in ('skipped', 'unverified', 'fail'):
            self.rows[-1]['status'] = status
            self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)
        self.rows[-1].update(status='pass', commit='bad')
        self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)
        self.rows.pop()
        self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)

    def test_evidence_tamper(self):
        path = self.directory / self.rows[0]['evidence'][0]
        path.write_text('{}')
        self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)
        path.unlink()
        self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)

    def test_frozen_tree(self):
        identity = dict(commit='a', tree='tree', dirty=False)
        with patch.object(gate, 'identity', return_value=identity), \
             patch.object(gate, 'artifacts', return_value={'archive': 'abc'}) as hashes, \
             patch.object(gate, 'comparison', return_value=('b', None)):
            gate.unchanged(self.report)
            for changed in ({'dirty': True}, {'commit': 'other'}, {'tree': 'wrong'}):
                with patch.dict(identity, changed):
                    self.assertRaises(Invalid, gate.unchanged, self.report)
            hashes.return_value = {'archive': 'wrong'}
            self.assertRaises(Invalid, gate.unchanged, self.report)

    def test_promotion(self):
        with patch.object(gate, 'git', return_value='other'):
            self.assertRaises(Invalid, gate.comparison, 'a', 'v1.0.0-rc.2')
        for path in ('go.mod', 'database/migrations/initial.go', 'ui/sdk/flint-vue.tgz', 'docs/tool.py'):
            with patch.object(gate, 'git', side_effect=['a', 'v1.0.0-rc.2', 'b', '', path]):
                self.assertRaises(Invalid, gate.comparison, 'a', 'v1.0.0')
        with patch.object(gate, 'git', side_effect=['a', 'v1.0.0-rc.2\nv1.0.0-rc.10', 'b', '',
                                                  'README.md\0docs/changes.md\0']):
            self.assertEqual(gate.comparison('a', 'v1.0.0'), ('b', 'v1.0.0-rc.10'))

    def test_silent_success(self):
        with tempfile.TemporaryDirectory() as folder:
            for target in gate.CHECKS:
                with self.subTest(target=target):
                    self.assertRaises(Invalid, validate, target, '', Path(folder), self.report)
        self.assertRaises(Invalid, browser, 'Running 2 tests using 1 worker\n  1 passed (3s)\n  1 skipped\n', True)

    def test_upgrade_cells(self):
        rows = [dict(engine=engine, client=client, status='pass', snapshotAt='2026-12-01T00:00:00Z',
                     restoreSeconds=3, browser=True, worker=True, redelivery=True, restore=True, revoked=True,
                     secret='private') for engine in ('sqlite', 'postgres', 'mysql') for client in ('react', 'vue')]
        data = {'from': 'b', 'to': 'a', 'cells': rows}
        self.assertNotIn('private', json.dumps(upgrades(data, self.report)))
        for change in ({'status': 'skipped'}, {'revoked': False}, {'client': 'vue'}, {'restore': False}):
            with patch.dict(rows[0], change):
                self.assertRaises(Invalid, upgrades, data, self.report)
        rows.pop()
        self.assertRaises(Invalid, upgrades, data, self.report)

    def test_filtered_coverage(self):
        row = dict(passedTopLevel=1, skipped=[{'test': 'github.com/assurrussa/flint/TestHTTPProfile',
                                              'reason': 'private'}])
        data = dict(mode='root', commit='a', dirty=False, redisFanout=False, modules={'.': row},
                    statements=dict(meetsTarget=True, covered=85, total=100))
        self.assertNotIn('private', json.dumps(coverage('root', data, 'a')))
        row['skipped'][0]['test'] = 'TestBackgroundImportWorkerRestart'
        self.assertRaises(Invalid, coverage, 'root', data, 'a')

    def test_no_host_fixtures(self):
        with patch.dict(os.environ, {'FLINT_TEST_MYSQL_URL': 'private', 'GOFLAGS': '-run=^none$',
                                    'MAKEFLAGS': '-n', 'DATABASE_URL': 'private'}):
            env = gate.environment(self.report, Path('.'))
            for key in ('FLINT_TEST_MYSQL_URL', 'GOFLAGS', 'MAKEFLAGS', 'DATABASE_URL'):
                self.assertNotIn(key, env)


if __name__ == '__main__':
    unittest.main()
