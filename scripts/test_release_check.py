"""Regression checks for release failures and evidence filtering."""
import hashlib
import io
import json
import os
from pathlib import Path
from runpy import run_path
import subprocess
import tarfile
import tempfile
import threading
import unittest
from unittest.mock import patch

import release_check as gate
from parallel_browser import REQUIRED
from release_modules import DEPENDENCIES
from release_policy import PINS, SERIES, CHECKPOINT, BASELINE, matrix_source, shared_dependencies, stable_sources, supported
from release_evidence import (ANALYTICS, ARCHIVES, LEGACY_SSO_BASE, MODULE, MODULES, OPTIONAL, PACKAGE_BASE, VIDEO_CASES,
                              Invalid, analytics_restart, browser, coverage, integration_set, panel_extensions,
                              sdk_archives, section_counts, stage_timings, upgrades, validate, verify_full_browser,
                              video_restarts)
from upgrade_client import archive_proof
from upgrade_mcp import RC1


def browser_log(skip_count=19):
    runs = {profile: [] for profile in ('main', 'appearance', 'accounts', 'host', 'independent',
                                        'sdk', 'guest-mfa', 'composition', 'diagnostics', 'invitations')}
    for client, spec, title in REQUIRED:
        runs['diagnostics' if spec == 'feedback' else 'invitations'].append(('✓', client, spec, title))
    seen = set()
    for i, name in enumerate(OPTIONAL['browser']):
        client, spec, title = name.split(' ', 2)
        source = {'accounts': 'accounts', 'appearance': 'appearance'}.get(spec, 'main')
        if spec == 'notification-preferences':
            profile = 'independent' if title.startswith('notification submission') else 'host'
            if name in seen:
                source = 'host' if profile == 'independent' else 'independent'
        else:
            profile = {'accounts': 'guest-mfa', 'admin': 'sdk', 'appearance': 'appearance',
                       'module-composition': 'composition'}[spec]
        if i < skip_count:
            runs[source].append(('-', client, spec, title))
        if name not in seen:
            project = 'custom-' + client if spec in ('accounts', 'admin') else client
            runs[profile].append(('✓', 'react' if spec == 'appearance' else project, spec, title))
            seen.add(name)
    runs['main'].extend(('✓', ('vue', 'react')[i % 2], 'accounts', f'https://private.invalid/?secret={i}') for i in range(392))
    runs['appearance'].append(('✓', 'vue', 'appearance', 'vue controls'))
    runs['accounts'].extend(('✓', client, 'accounts', 'sign in') for client in ('react', 'vue'))
    log = []

    def add_run(projects, marker=None, cases=1):
        if marker:
            log.append('Browser profile ' + marker)
        log.append(f'Running {len(projects) * cases} tests using 2 workers')
        log.extend(f'  ✓  {i} [{project}] › tests/example.spec.js:1:1 › smoke {i} (1s)'
                   for i, project in enumerate(projects * cases, 1))
        log.append(f'  {len(projects) * cases} passed (3s)')

    for stage, profiles in [('check-browser-STANDARD', ('main', 'appearance')),
                            ('check-browser-ACCOUNTS', ('accounts',)),
                            ('check-browser-REQUIRED', ('diagnostics', 'invitations')),
                            ('test-clean-consumer', ('sdk', 'guest-mfa', 'composition')),
                            ('check-browser-NOTIFICATIONS', ('host', 'independent'))]:
        for profile in profiles:
            rows = runs[profile]
            if not rows:
                continue
            if profile != 'accounts':
                log.append('Browser profile ' + profile)
            log.append(f'Running {len(rows)} tests using 2 workers')
            log.extend(f'  {mark}  {i} [{project}] › tests/{spec}.spec.js:1:1 › {title}' + (' (1s)' if mark == '✓' else '')
                       for i, (mark, project, spec, title) in enumerate(rows, 1))
            skipped = sum(row[0] == '-' for row in rows)
            if skipped:
                log.append(f'  {skipped} skipped')
            log.append(f'  {len(rows) - skipped} passed (3s)')
        if stage == 'test-clean-consumer':
            for _ in range(6):
                add_run(('custom-react', 'custom-vue'))
        log.append(f'Stage {stage} pass 1.00s')
    clients = ('react', 'vue')
    for stage in gate.CHECK_STAGES:
        if f'Stage {stage} pass 1.00s' in log or stage == 'check-browser-VIDEO':
            continue
        if stage == 'check-browser-TRANSLATIONS':
            for profile in ('fallback', 'missing', 'required'):
                add_run(clients, profile)
        elif stage == 'test-browser-minimal':
            add_run((*clients, 'react-bare', 'vue-bare'))
        elif stage == 'test-packaged-ui':
            for _ in range(5):
                add_run(('custom-react', 'custom-vue'))
        elif stage.startswith('check-browser-'):
            for _ in range(4 if stage == 'check-browser-TELEMETRY' else 1):
                sizes = {'SECTIONS': 7, 'INSPECTOR': 3, 'MODEL_FIELDS': 3, 'WIZARD': 2, 'WIZARD_DRAFTS': 4}
                add_run(clients, cases=sizes.get(stage.removeprefix('check-browser-'), 1))
        else:
            continue
        log.append(f'Stage {stage} pass 1.00s')
    return '\n'.join(log)


def extension_stages():
    stages = {}
    for name, spec, titles in (
            ('WIZARD', 'wizard', ['memory-only steps', 'access']),
            ('WIZARD_DRAFTS', 'wizard', ['restores one staff draft', 'save', 'back', 'skip']),
            ('MODEL_FIELDS', 'model-fields', ['grant', 'deny', 'Back denies the field map after the owner revokes its grant']),
            ('INSPECTOR', 'inspector', [
                'a site session and site credentials cannot open the independent panel or inspect SQL',
                'inspect page and SQL separately, expand queries by keyboard in both themes',
                'a second user receives metrics only and loses them on history traversal after revocation',
            ])):
        stages['check-browser-' + name] = '\n'.join(
            f'✓  1 [{client}] › tests/{spec}.spec.js:3:1 › {title} (1.0s)'
            for client in ('react', 'vue') for title in titles)
    stages['check-browser-TELEMETRY'] = '\n'.join(
        f'Telemetry mode={mode} export={export} passed in 1s'
        for mode, export in (('off', True), ('extended', False), ('basic', True), ('extended', True)))
    return stages


class ReleaseTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.archives = {name: archive_proof(Path(path).read_bytes(), name) for name, path in ARCHIVES.items()}
        cls.browser = browser(browser_log(), True)
        timings = dict(jobs=3, seconds=1, stages={name: dict(status='pass', startSeconds=0, seconds=1)
                                                  for name in gate.CHECK_STAGES})
        cls.full = dict(browser=cls.browser, modules=list(MODULES), timings=timings, uiPassed=564,
                        sectionPasses={'react': 7, 'vue': 7}, orders=['react', 'vue'], sections=2, actionForms=2,
                        actionFormClients=['react', 'vue'], analytics=ANALYTICS, videoRestarts=VIDEO_CASES,
                        extensions=panel_extensions(extension_stages()))

    def setUp(self):
        # The fixtures below model the v1.0.0 series even after the live pins move.
        versions = {key: 'v1.0.0' if key == MODULE else 'v0.1.0' for key in SERIES}
        for override in (patch.dict(SERIES, versions), patch.object(gate, 'TARGET', 'v1.0.0'),
                         patch.dict(PINS, upgradeFrom=[])):
            override.start()
            self.addCleanup(override.stop)
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.directory = Path(folder.name)
        self.rows = [dict(name=name, commit='a', status='pass', evidence=[name + '.json']) for name in gate.CHECKS]
        hashes = {path: self.archives[name]['sha256'] for name, path in ARCHIVES.items()}
        self.report = dict(commit='a', tree='tree', base='b', baseTag=None, tag=None, mode='local', packageBase=PACKAGE_BASE,
                           dirty=False, artifacts=hashes, checks=self.rows,
                           upgradeSources=[dict(commit=sha, tag=None) for sha in dict.fromkeys((BASELINE, CHECKPOINT))])
        for row in self.rows:
            path = self.directory / row['evidence'][0]
            result = {'count': 1}
            if row['name'] == 'check-all':
                result = self.full
            if row['name'] == 'test-upgrade-matrix':
                result = dict(paths=[self.upgrade_proof(sha) for sha in dict.fromkeys((BASELINE, CHECKPOINT))])
            if row['name'] in ('check-api', 'test-api-consumers'):
                packages = {}
                for name, archive in self.archives.items():
                    proof = dict(**archive, sourceSHA256='a' * 64, lockSHA256='b' * 64, browser=True)
                    packages[name] = dict(status='compatible', before=proof, after=proof)
                result = dict(packageBase=PACKAGE_BASE, archives=packages)
            gate.write(path, dict(name=row['name'], commit='a', result=result))
            row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()

    @staticmethod
    def upgrade_proof(sha):
        schema = 'legacy' if sha == LEGACY_SSO_BASE else 'providers'
        rows = [dict(engine=engine, client=client, status='pass', snapshotAt='2026-12-01T00:00:00Z',
                     restoreSeconds=3, browser=True, worker=True, redelivery=True, restore=True, revoked=True,
                     sso=dict(source=schema, target='providers', restored=True),
                     optional=dict(source='first-schema', reports=True, drafts=True, disabled=True, restored=True))
                for engine in ('sqlite', 'postgres', 'mysql') for client in ('react', 'vue')]
        return {'from': sha, 'to': 'a', 'cells': rows}

    @staticmethod
    def archive_at_revision(command, **kwargs):
        return Path(command[-1].split(':')[1]).read_bytes()

    def test_failure_discloses_only_a_known_target(self):
        log = ['make[1]: *** [secret-host] Error 1', 'fake URL', 'make[2]: *** [Makefile:132: ui-check-generated] Error 1']
        self.assertEqual(gate.command_failure(2, log), 'Command failed (exit 2) in ui-check-generated')
        self.assertEqual(gate.command_failure(1, log[:2]), 'Command failed (exit 1)')

    def test_required(self):
        with patch('release_evidence.subprocess.check_output', side_effect=self.archive_at_revision):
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

    def test_rebuilt_baseline_must_match_installed_consumer(self):
        def different_ui(cmd, **kwargs):
            if cmd[:3] == ['git', 'rev-parse', '--verify']:
                return cmd[3] + '\n'
            raise subprocess.CalledProcessError(1, cmd)

        self.report['versions'] = {'sdk': next(iter(self.archives.values()))['version']}
        row = next(row for row in self.rows if row['name'] == 'check-api')
        path = self.directory / row['evidence'][0]
        record = json.loads(path.read_text())
        with patch('release_evidence.subprocess.check_output', side_effect=different_ui):
            gate.verify_files(self.report, self.directory, historical=True)
            for field, value in (('version', '0.0.0'), ('sha256', '0' * 64)):
                with patch.dict(record['result']['archives'][next(iter(ARCHIVES))]['before'], {field: value}):
                    gate.write(path, record)
                    row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()
                    self.assertRaisesRegex(Invalid, 'Inconsistent baseline', gate.verify_files,
                                           self.report, self.directory, True)

    def test_frozen_tree(self):
        identity = dict(commit='a', tree='tree', dirty=False)
        self.report['rehearsalVersions'] = gate.next_candidate([])
        self.report['contentProof'] = {'uiTree': 'u'}
        with patch.object(gate, 'identity', return_value=identity), \
             patch.object(gate, 'artifacts', return_value=self.report['artifacts']) as hashes, \
             patch.object(gate, 'content_proof', return_value=self.report['contentProof']) as proof, \
             patch.object(gate, 'git', return_value='') as tags, \
             patch.object(gate, 'comparison', return_value=('b', None)):
            gate.unchanged(self.report)
            with patch.dict(self.report, upgradeSources=[]):
                self.assertRaisesRegex(Invalid, 'Upgrade sources changed', gate.unchanged, self.report)
            tags.return_value = 'integrations/mcp/v0.1.0-rc.1'
            self.assertRaisesRegex(Invalid, 'Proposed RC versions changed', gate.unchanged, self.report)
            tags.return_value = ''
            with patch.dict(self.report, candidateRC='3',
                            rehearsalVersions=gate.select_candidate(['v1.0.0-rc.1'], '3')):
                tags.return_value = 'v1.0.0-rc.1'
                gate.unchanged(self.report)
                tags.return_value = 'v1.0.0-rc.3'
                self.assertRaisesRegex(Invalid, 'greater than existing rc.3', gate.unchanged, self.report)
            with patch.dict(self.report, candidateRC='0'):
                self.assertRaisesRegex(Invalid, 'Invalid candidate RC', gate.unchanged, self.report)
            tags.return_value = ''
            for changed in ({'dirty': True}, {'commit': 'other'}, {'tree': 'wrong'}):
                with patch.dict(identity, changed):
                    self.assertRaises(Invalid, gate.unchanged, self.report)
            proof.return_value = {'uiTree': 'other'}
            self.assertRaisesRegex(Invalid, 'Content proof changed', gate.unchanged, self.report)
            proof.return_value = self.report['contentProof']
            hashes.return_value = {'archive': 'wrong'}
            self.assertRaises(Invalid, gate.unchanged, self.report)

    def test_stable_upgrade_paths(self):
        for target, tags, sources in (
                ('v1.0.2', ['v1.0.1'], ['v1.0.1']),
                ('v1.1.0', ['v1.0.9', 'v1.0.10', 'v1.1.0-rc.3'], ['v1.0.10']),
                ('v1.2.0', ['v1.0.3', 'v1.1.0', 'v1.1.1'], ['v1.1.1', 'v1.0.3'])):
            with self.subTest(target=target):
                self.assertEqual(stable_sources(tags, sources[::-1], target), sources)
        self.assertRaisesRegex(ValueError, 'preceding stable', stable_sources,
                               ['v1.0.1', 'v1.0.2'], ['v1.0.1'], 'v1.1.0')
        self.assertRaisesRegex(ValueError, 'Missing supported stable', stable_sources,
                               ['v1.0.1-rc.2'], ['v1.0.1'], 'v1.1.0')
        for source in ('v0.9.0', 'v1.1.0', 'v1.1.1', 'v1.0.0-rc.1', 'v1.00.1', 'latest'):
            self.assertRaises(ValueError, supported, [source], 'v1.1.0')
        for sources in ('v1.0.0', [{}], ['v1.0.0', 'v1.0.0']):
            self.assertRaisesRegex(ValueError, 'exactly once', supported, sources, 'v1.1.0')

    def test_matrix_defaults_and_explicit_skips(self):
        self.assertEqual(matrix_source('', 'HEAD'), BASELINE)
        self.assertEqual(matrix_source('a9e49f4a', 'HEAD'), 'a9e49f4a')
        with patch.dict(SERIES, {MODULE: 'v1.2.0'}), patch.dict(PINS, upgradeFrom=['v1.0.3', 'v1.1.1']):
            self.assertEqual(matrix_source('', 'HEAD'), 'refs/tags/v1.1.1')
            self.assertEqual(matrix_source('v1.0.3', 'v1.2.0-rc.3'), 'refs/tags/v1.0.3')
            self.assertRaisesRegex(ValueError, 'Unsupported direct', matrix_source, 'refs/tags/v1.0.2', 'HEAD')
            self.assertRaisesRegex(ValueError, 'outside', matrix_source, 'v1.1.1', 'v1.3.0')

    def test_first_candidate_checks_schema_commits_even_after_an_rc(self):
        with patch.object(gate, 'git', return_value='v1.0.0-rc.1'):
            self.assertEqual(gate.upgrade_sources('head'), [(BASELINE, None)])
        distinct = 'a9e49f4a58a4f15c4de3a5eadffe4b19b7d4c3e7'
        with patch.object(gate, 'CHECKPOINT', distinct), patch.object(gate, 'git', return_value='v1.0.0-rc.1'):
            sources = gate.upgrade_sources('head')
        self.assertEqual(sources, [(BASELINE, None), (distinct, None)])
        report = dict(upgradeSources=[dict(commit=sha, tag=label) for sha, label in sources])
        both = threading.Barrier(2, timeout=5)

        def recover(_name, _report, source):
            both.wait()
            return source['commit']

        with patch.dict(os.environ, FLINT_CHECK_JOBS='4', FLINT_TEST_SERIAL='0'), \
                patch.object(gate, 'run_case', side_effect=recover):
            self.assertEqual(gate.execute('test-upgrade-matrix', report)['paths'], [BASELINE, distinct])

    def test_parallel_release_preserves_barrier_and_reports_failure(self):
        self.report['versions'] = {}
        first = threading.Barrier(2, timeout=5)
        remaining = threading.Barrier(2, timeout=5)
        done = threading.Event()

        def execute(name, report, directory, shared):
            if name in ('check-all', 'test-import-restart'):
                first.wait()
            if name == 'check-all':
                done.set()
            if name in ('test-upgrade-matrix', 'test-api-consumers'):
                remaining.wait()
            if name in ('test-api-consumers', 'test-client-compatibility'):
                self.assertTrue(done.is_set())
            if name == 'test-sso':
                raise Invalid('Synthetic failure')
            return dict(versions={})

        with patch.dict(os.environ, FLINT_CHECK_JOBS='3', FLINT_TEST_SERIAL='0'), \
                patch.object(gate, 'execute', side_effect=execute) as invoked, patch('builtins.print'):
            gate.run_checks(self.report, self.directory)
        self.assertCountEqual([call.args[0] for call in invoked.call_args_list], list(gate.CHECKS))
        self.assertEqual([row['name'] for row in self.rows if row['status'] != 'pass'], ['test-sso'])
        self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)

    def test_patch_promotion_uses_only_the_selected_series(self):
        versions = 'v1.0.1-rc.2\nv1.0.1-rc.10\nv1.1.0-rc.30'
        with patch.dict(SERIES, {MODULE: 'v1.0.1'}), patch.object(gate, 'TARGET', 'v1.0.1'):
            with patch.object(gate, 'git', side_effect=['a', versions, 'b', '', '']):
                self.assertEqual(gate.comparison('a', 'v1.0.1'), ('b', 'v1.0.1-rc.10'))
            with patch.object(gate, 'git', side_effect=['a', 'v1.0.0-rc.1']):
                self.assertRaisesRegex(Invalid, 'verified RC', gate.comparison, 'a', 'v1.0.1')
            self.assertRaises(Invalid, gate.comparison, 'a', 'v1.0.0')

    def test_promotion(self):
        with patch.object(gate, 'git', side_effect=subprocess.CalledProcessError(1, 'git')):
            with self.assertRaisesRegex(Invalid, 'Missing core release tag'):
                gate.comparison('a', 'v1.0.0-rc.2')
        with patch.object(gate, 'git', return_value='other'):
            self.assertRaises(Invalid, gate.comparison, 'a', 'v1.0.0-rc.2')
        for path in ('go.mod', 'database/migrations/initial.go', 'ui/sdk/flint-vue.tgz', 'docs/tool.py'):
            with patch.object(gate, 'git', side_effect=['a', 'v1.0.0-rc.2', 'b', '', path]):
                self.assertRaises(Invalid, gate.comparison, 'a', 'v1.0.0')
        with patch.object(gate, 'git', side_effect=['a', 'v1.0.0-rc.2\nv1.0.0-rc.10', 'b', '',
                                                  'README.md\0docs/changes.md\0docs/ru/changes.md\0']):
            self.assertEqual(gate.comparison('a', 'v1.0.0'), ('b', 'v1.0.0-rc.10'))

    def test_local_promotion_on_same_commit(self):
        self.report.update(promotion=True)
        with patch.object(gate, 'git', side_effect=['v1.0.0-rc.1', 'a', '', '']):
            self.assertEqual(gate.comparison_for(self.report), ('a', 'v1.0.0-rc.1'))

    def test_stable_rehearsal_requires_verified_promotion(self):
        versions = run_path(str(Path(__file__).with_name('test-integrations.py')))['local_versions']
        proof = str((self.directory / 'published.json').resolve())
        with patch.dict(os.environ, FLINT_RC_REPORT=proof, clear=True), \
             patch.dict(PINS, sdk='1.0.0'), \
             patch.object(gate, 'identity', return_value=dict(commit='a', tree='tree', dirty=False)), \
             patch.object(gate, 'artifacts', return_value={}), \
             patch.object(gate, 'content_proof', return_value={'uiTree': 'u'}), \
             patch.object(gate, 'versions', return_value={'sdk': '1.0.0'}) as tools, \
             patch.object(gate, 'comparison', return_value=('a', 'v1.0.0-rc.3')), \
             patch.object(gate, 'upgrade_sources', return_value=[(BASELINE, None)]), \
             patch.object(gate, 'git', return_value='v1.0.0-rc.3') as tags, \
             patch.object(gate, 'verify_rc') as verify:
            report = {'checks': []}
            gate.initialize(report)
            verify.assert_called_once_with(report)
            tools.assert_called_once_with('1.0.0')
            self.assertEqual(report['rehearsalVersions'], SERIES)
            child = gate.environment(report, self.directory, 'test-integrations')
            self.assertEqual(child['FLINT_RC_REPORT'], proof)
            self.assertNotIn('FLINT_CANDIDATE_RC', child)
            self.assertNotIn('FLINT_RC_REPORT', gate.environment(report, self.directory, 'check-all'))
            with patch.dict(os.environ, child, clear=True):
                self.assertEqual(versions('a', None), SERIES)
                self.assertRaisesRegex(SystemExit, 'Cannot combine', versions, 'a', '3')
                self.assertRaisesRegex(SystemExit, 'at HEAD', versions, 'other', None)
            gate.unchanged(report)
            with patch.dict(report, rehearsalVersions=gate.next_candidate([])):
                self.assertRaises(Invalid, gate.unchanged, report)
            tags.return_value = 'integrations/mcp/v0.1.0'
            self.assertRaises(gate.ReleasedSeries, gate.unchanged, report)
            tags.return_value = 'v1.0.0-rc.3'
            verify.side_effect = Invalid('Missing published RC')
            self.assertRaisesRegex(Invalid, 'Missing published RC', gate.initialize, {'checks': []})
            self.assertRaisesRegex(SystemExit, 'Missing published RC', versions, 'a', None)

    def test_rehearsal_evidence_binds_all_pins_to_the_release_channel(self):
        versions = dict(SERIES)
        consumers = dict(core={MODULE: versions[MODULE]}, joint=versions, starter=versions)
        for path in gate.ADAPTERS.values():
            consumers[path.rsplit('/', 1)[-1]] = {m: versions[m] for m in DEPENDENCIES[path] | {path}}
        report = dict(commit='a', mode='local', promotion=True, rehearsalVersions=versions)
        data = dict(report, status='pass', rehearsal=True, versions=versions, consumers=consumers,
                    dependencies={k: shared_dependencies(v) for k, v in consumers.items()},
                    adapterCommits=dict.fromkeys(gate.ADAPTERS.values(), 'b' * 40),
                    sums=dict.fromkeys(versions, dict.fromkeys(('Sum', 'GoModSum'), 'h1:' + 'a' * 43 + '=')),
                    checks=[dict(criteria=['B2.1'], status='unverified', published=False, reason='Local'),
                            dict(criteria=['B2.2'], status='pass'),
                            dict(criteria=['B2.3'], status='pass', processor='loopback'),
                            dict(criteria=['B2.4'], status='pass', issuer='loopback')])
        self.assertEqual(integration_set(data, report, True)['versions'], SERIES)
        with patch.dict(report, promotion=False):
            self.assertRaises(Invalid, integration_set, data, report, True)
        with patch.dict(versions, gate.next_candidate([])):
            self.assertRaises(Invalid, integration_set, data, report, True)
        with patch.dict(versions, {MODULE + '/integrations/mcp': 'v0.1.0-rc.3'}):
            self.assertRaises(Invalid, integration_set, data, report, True)

    def test_release_channels(self):
        stable = dict.fromkeys(gate.ADAPTERS, 'v0.1.0')
        candidates = {key: f'v0.1.0-rc.{n}' for n, key in enumerate(gate.ADAPTERS, 2)}
        with patch.object(gate, 'git', return_value='a' * 40):
            for tag, versions, wrong in [('v1.0.0', stable, candidates), ('v1.0.0-rc.1', candidates, stable)]:
                self.assertEqual(gate.adapter_commits(tag, versions), dict.fromkeys(gate.ADAPTERS.values(), 'a' * 40))
                for key in gate.ADAPTERS:
                    with patch.dict(versions, {key: wrong[key]}), self.assertRaisesRegex(Invalid, 'RC or all be stable'):
                        gate.adapter_commits(tag, versions)
        with patch.object(gate, 'git', side_effect=subprocess.CalledProcessError(1, 'git')):
            with self.assertRaisesRegex(Invalid, 'Missing release tag'):
                gate.adapter_commits('v1.0.0', stable)
        with patch.object(gate, 'git', return_value='abc1234'):
            self.assertRaises(Invalid, gate.adapter_commits, 'v1.0.0', stable)

    def test_published_adapter_tags_are_frozen(self):
        requested = dict.fromkeys(gate.ADAPTERS, 'v0.1.0-rc.1')
        requested['FLINT_MCP_VERSION'] = 'v0.1.0-rc.2'
        expected = {path: str(index) * 40 for index, path in enumerate(gate.ADAPTERS.values(), 1)}
        refs = {
            f'refs/tags/{path.removeprefix(MODULE + "/")}/{requested[key]}^{{commit}}': expected[path]
            for key, path in gate.ADAPTERS.items()
        }
        with patch.dict(os.environ, requested, clear=True, FLINT_RELEASE_MODE='published', FLINT_RELEASE='v1.0.0-rc.1'), \
             patch.object(gate, 'identity', return_value=dict(commit='a', tree='tree', dirty=False)), \
             patch.object(gate, 'artifacts', return_value={}), \
             patch.object(gate, 'content_proof', return_value={'uiTree': 'u'}), \
             patch.object(gate, 'versions', return_value={}) as versions_mock, \
             patch.object(gate, 'comparison', return_value=('b', None)), \
             patch.object(gate, 'upgrade_sources', return_value=[(BASELINE, None), (CHECKPOINT, None)]), \
             patch.object(gate, 'git', side_effect=lambda *args: refs[args[-1]]):
            report = {'checks': []}
            gate.initialize(report)
            versions_mock.assert_called_once_with('1.0.0-rc.1')
            self.assertEqual(report['adapterCommits'], expected)
            gate.unchanged(report)
            refs['refs/tags/integrations/mcp/v0.1.0-rc.2^{commit}'] = '9' * 40
            with self.assertRaisesRegex(Invalid, 'Adapter tag changed'):
                gate.unchanged(report)

    def test_reject_relabelled_local_report(self):
        label = 'v1.0.0-rc.1'
        sdk_ver = next(iter(self.archives.values()))['version']
        self.report.update(mode='published', tag=label, passed=True, pins=PINS)
        candidate = dict(base='a', baseTag=label, commit='a', mode='published', tag='v' + sdk_ver)
        path = self.directory / 'report.json'
        def resolve(*args):
            return 'tree' if args[-1] == 'a^{tree}' else 'a' * 40

        with patch.dict(os.environ, FLINT_RC_REPORT=str(path)), patch.object(gate, 'git', side_effect=resolve), \
             patch.object(gate, 'artifacts', return_value=self.report['artifacts']), \
             patch('release_evidence.subprocess.check_output', side_effect=self.archive_at_revision):
            gate.write(path, self.report)
            self.assertRaises(Invalid, gate.verify_rc, candidate)
            versions = {MODULE: label, **{path: 'v0.1.0-rc.1' for path in gate.ADAPTERS.values()}}
            self.report['requestedAdapters'] = dict.fromkeys(gate.ADAPTERS, 'v0.1.0-rc.1')
            self.report['adapterCommits'] = dict.fromkeys(gate.ADAPTERS.values(), 'a' * 40)
            self.report['versions'] = {'sdk': sdk_ver, 'modules': versions}
            for row in self.rows:
                if row['name'] not in ('test-integrations', 'test-first-login'):
                    continue
                proof = self.directory / row['evidence'][0]
                result = (dict(version=label) if row['name'] == 'test-first-login'
                          else dict(versions=versions, published=True, adapterCommits=self.report['adapterCommits']))
                gate.write(proof, dict(name=row['name'], commit='a', result=result))
                row['sha256'] = hashlib.sha256(proof.read_bytes()).hexdigest()
            gate.write(path, self.report)
            gate.verify_rc(candidate)
            for change in (dict(commit='other'), dict(tree='wrong'), dict(tag='v1.1.0-rc.1'),
                           dict(pins={}), dict(upgradeSources=[]), dict(artifacts={'old.tgz': 'outdated'})):
                with self.subTest(change=change):
                    gate.write(path, dict(self.report, **change))
                    self.assertRaises(Invalid, gate.verify_rc, candidate)
            gate.write(path, self.report)
            with patch.object(gate, 'git', side_effect=lambda *args: 'b' * 40 if '/mcp/' in args[-1] else resolve(*args)):
                with self.assertRaisesRegex(Invalid, 'Adapter tag changed'):
                    gate.verify_rc(candidate)
            with patch.dict(self.report['adapterCommits'], {MODULE + '/integrations/mcp': 'c' * 40}):
                with self.assertRaisesRegex(Invalid, 'commits differ'):
                    gate.verify_files(self.report, self.directory)
            self.report['requestedAdapters']['FLINT_MCP_VERSION'] = 'v0.1.0-rc.2'
            gate.write(path, self.report)
            self.assertRaises(Invalid, gate.verify_rc, candidate)

    @staticmethod
    def first_login_fixture():
        cases = ['two interactive account creations', 'four ineligible targets rejected',
                 'generated resource denies unassigned staff']
        host = ['TestStaffPolicy', 'TestSiteReset', 'TestSiteVerification', 'TestSiteSocialPolicy']
        for client in ('react', 'vue'):
            for mode in ('site', 'independent'):
                for base in ('admin', 'office'):
                    host.append(f'TestSiteSocialBrowser/{mode}/{client}/{base}')
            for mode in ('independent /admin', 'independent /office', 'posts /office',
                         'host /admin', 'host-posts /office', 'removed /office', 'analytics /office',
                         'access /admin', 'access /office'):
                cases.append(f'{mode} {client}')
        log = ('--- PASS: TestPublishPost (0.01s)\nInstalling a with an empty GOMODCACHE\nall modules verified\ngo.laravel.com ' + PINS['laravel'] + '\n'
               + 'laravel/go ' + PINS['template']['commit'] + ' go 1.27.5\n'
               + 'go version ' + PINS['go'] + ' linux/amd64\n'
               + '--- PASS: TestSiteSocialBrowser (1.00s)\n--- PASS: TestPrivate (0.01s)\n'
               + ''.join(f'    --- PASS: {test} (0.01s)\n' for test in host)
               + ''.join(f'PASS {name}\n' for name in cases) + MODULE + ' ')
        return log, host

    def test_first_login_requires_host_policy_and_every_social_browser_case(self):
        log, host = self.first_login_fixture()
        version = 'v1.0.0-rc.2'
        cells = ['react/admin', 'react/office', 'vue/admin', 'vue/office']
        for mode in ('local', 'published'):
            report = dict(self.report, mode=mode, tag=version if mode == 'published' else None)
            result = validate('test-first-login', log + version, self.directory, report)
            self.assertEqual(result['hostSignIn'], dict(staffPolicy=True, passwordReset=True, verification=True,
                                                       socialPolicy=True, socialBrowser=dict(site=cells, independent=cells)))
            self.assertNotIn('TestPrivate', json.dumps(result))
            for test in host:
                with self.subTest(mode=mode, test=test):
                    skipped = log.replace('--- PASS: ' + test, '--- SKIP: ' + test)
                    self.assertRaises(Invalid, validate, 'test-first-login', skipped + version, self.directory, report)

    def test_go_versions_before_and_after_rc(self):
        log, _ = self.first_login_fixture()
        for version in ('v0.0.0-20261218122214-67f059812fed', 'v1.0.0-rc.1', 'v1.0.0',
                        'v1.0.0-rc.1.0.20261218122214-67f059812fed', 'v1.0.1-0.20261218122214-67f059812fed'):
            evidence = validate('test-first-login', log + version, self.directory, self.report)
            self.assertEqual(evidence['version'], version)
            self.assertTrue(evidence['posts'])
            for proof in ('PASS posts /office vue', 'host-posts /office react', 'removed /office vue', 'analytics /office react',
                          'generated resource denies unassigned staff', '--- PASS: TestPublishPost ('):
                self.assertRaises(Invalid, validate, 'test-first-login', log.replace(proof, 'unrelated') + version,
                                  self.directory, self.report)
        self.report.update(mode='published', tag='v1.0.0')
        self.assertRaises(Invalid, validate, 'test-first-login', log + 'v1.0.0-rc.1', self.directory, self.report)

    def test_silent_success(self):
        with tempfile.TemporaryDirectory() as folder:
            for target in gate.CHECKS:
                with self.subTest(target=target):
                    self.assertRaises(Invalid, validate, target, '', Path(folder), self.report)
        self.assertRaises(Invalid, browser, 'Running 2 tests using 1 worker\n  1 passed (3s)\n  1 skipped\n', True)

    def test_required_browser_profiles_and_alternate_passes(self):
        for count in range(20):
            log = browser_log(count)
            data = browser(log, True)
            self.assertEqual(data['skipped'], count)
            self.assertEqual(len(data['alternatives']), count)
            self.assertEqual(len(data['alternatePasses']), 13)
            verify_full_browser(dict(self.full, browser=json.loads(json.dumps(data))))
        log = browser_log(0)
        for case in self.browser['required'] + self.browser['alternatePasses']:
            title = case['title']
            with self.subTest(title=title, project=case['project']), self.assertRaises(Invalid):
                browser(log.replace(f"[{case['project']}] › tests/{case['spec']}.spec.js:1:1 › {title}",
                                    f"[{case['project']}] › tests/{case['spec']}.spec.js:1:1 › other case"), True)
        for before, after in (('Browser profile independent', 'Browser profile host'),
                              ('Browser profile host', 'Browser profile main'),
                              ('Browser profile diagnostics', 'Browser profile invitations'),
                              ('Browser profile guest-mfa', 'Browser profile sdk'),
                              ('[custom-react]', '[react]'), ('[custom-vue]', '[custom-react]'),
                              ('Stage check-browser-NOTIFICATIONS', 'Stage test-ui')):
            with self.subTest(before=before), self.assertRaises(Invalid):
                browser(log.replace(before, after), True)
        inflated = log.replace('392 passed', '393 passed').replace('Running 392', 'Running 393')
        self.assertRaises(Invalid, browser, inflated, True)
        duplicate = next(line for line in log.splitlines() if 'guest MFA' in line)
        before, group = log.split('Browser profile guest-mfa')
        group = group.replace('Running 2', 'Running 3').replace('2 passed', '3 passed')
        self.assertRaises(Invalid, browser, before + 'Browser profile guest-mfa' +
                          group.replace(duplicate, duplicate + '\n' + duplicate), True)

    def test_primary_log_requires_distinct_cases_and_each_profile(self):
        log = browser_log(0)
        for before, after in [('Browser profile main\n', ''), ('Browser profile missing', 'Browser profile required'),
                              ('private.invalid/?secret=2 (', 'private.invalid/?secret=0 ('),
                              ('[vue] › tests/example.spec.js', '[custom-vue] › tests/example.spec.js')]:
            self.assertIn(before, log)
            with self.subTest(before=before):
                self.assertRaises(Invalid, browser, log.replace(before, after), True)

    def test_profile_counts_must_support_the_recorded_cases_even_when_totals_agree(self):
        for stage in ('diagnostics', 'host', 'check-browser-INSPECTOR', 'check-browser-MODEL_FIELDS',
                      'check-browser-WIZARD', 'check-browser-WIZARD_DRAFTS', 'check-browser-SECTIONS'):
            result = json.loads(json.dumps(self.full))
            browser_data = result['browser']
            browser_data['profiles'][stage]['vue'][0] -= 1
            browser_data['passed'] -= 1
            with self.subTest(stage=stage):
                self.assertRaises(Invalid, verify_full_browser, result)

    def test_saved_matrix_requires_every_stage_and_module(self):
        row = next(row for row in self.rows if row['name'] == 'check-all')
        path = self.directory / row['evidence'][0]
        for change in ('missing', 'partial', 'failed', 'modules', 'client', 'profile', 'count'):
            result = json.loads(json.dumps(self.full))
            stage = 'check-browser-TRANSLATIONS'
            if change == 'missing':
                del result['timings']
            elif change == 'partial':
                del result['timings']['stages'][stage]
            elif change == 'failed':
                result['timings']['stages'][stage]['status'] = 'fail'
            elif change == 'modules':
                result['modules'].pop()
            elif change == 'client':
                del result['browser']['profiles']['fallback']['vue']
            elif change == 'profile':
                del result['browser']['profiles']['main']
            elif change == 'count':
                result['browser']['profiles']['check-browser-TELEMETRY']['vue'][0] += 1
            gate.write(path, dict(name='check-all', commit='a', result=result))
            row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()
            with self.subTest(change=change):
                self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)

    def test_recheck_profiles_even_with_matching_file_hash(self):
        row = next(row for row in self.rows if row['name'] == 'check-all')
        path = self.directory / row['evidence'][0]
        for key, replacement in [('orders', ['vue', 'vue']), ('orders', None), ('actionFormClients', ['react']),
                                 ('videoRestarts', []), ('analytics.revocation', False), ('sections', 1),
                                 ('extensions.inspector.vue', ['siteSessionDenied', 'separateSQL']),
                                 ('extensions.modelFields.react', []), ('extensions.wizard.vue', ['drafts']),
                                 ('extensions.browser.model-fields.react', 2), ('extensions.browser.wizard.vue', 5),
                                 ('browser.passed', 410), ('browser.passed', 411.0), ('browser.skipped', False),
                                 ('browser.alternatePasses', [])]:
            result = json.loads(json.dumps(self.full))
            result['browser'] = browser(browser_log(0), True)
            fields = key.split('.')
            obj = result
            for field in fields[:-1]:
                obj = obj[field]
            obj[fields[-1]] = replacement
            gate.write(path, dict(name='check-all', commit='a', result=result))
            row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()
            with self.subTest(key=key), self.assertRaisesRegex(Invalid, 'browser'):
                gate.verify_files(self.report, self.directory)

    def test_browser_report_preserves_each_skip_without_unrelated_output(self):
        self.assertNotIn('private.invalid', json.dumps(self.browser))
        self.assertEqual(len(self.browser['required']), 6)
        self.assertEqual(len(self.browser['alternatives']), 19)
        self.assertEqual([' '.join(pair['skipped'][k] for k in ('project', 'spec', 'title'))
                          for pair in self.browser['alternatives']], sorted(OPTIONAL['browser']))

    def test_recheck_ui_count_even_with_matching_file_hash(self):
        row = next(row for row in self.rows if row['name'] == 'check-all')
        path = self.directory / row['evidence'][0]
        record = json.loads(path.read_bytes())
        record['result']['uiPassed'] = 563
        gate.write(path, record)
        row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()
        with self.assertRaisesRegex(Invalid, 'Incomplete UI suite'):
            gate.verify_files(self.report, self.directory)

    def test_recheck_browser_proofs_even_with_matching_file_hash(self):
        row = next(row for row in self.rows if row['name'] == 'check-all')
        path = self.directory / row['evidence'][0]
        record = json.loads(path.read_bytes())
        for change in ('missing', 'required', 'duplicate', 'project', 'extra', 'unknown', 'source', 'profile'):
            data = json.loads(json.dumps(self.browser))
            pairs = data['alternatives']
            if change == 'missing':
                del data['alternatives']
            elif change == 'required':
                data['required'].pop()
            elif change == 'duplicate':
                pairs.pop()
            elif change == 'source':
                notifications = [p for p in pairs if p['skipped']['spec'] == 'notification-preferences']
                notifications[1]['skipped']['profile'] = notifications[0]['skipped']['profile']
            elif change == 'profile':
                proof = next(p for p in data['alternatePasses'] if p['profile'] == 'independent')
                proof['profile'] = 'host'
            elif change == 'project':
                pairs[0]['passed']['project'] = 'custom-vue'
            elif change == 'extra':
                pairs[0]['passed']['log'] = 'private'
            else:
                data['optional'][0] = 'unknown'
            record['result']['browser'] = data
            gate.write(path, record)
            row['sha256'] = hashlib.sha256(path.read_bytes()).hexdigest()
            with self.subTest(change=change), self.assertRaisesRegex(Invalid, 'browser'):
                gate.verify_files(self.report, self.directory)

    def test_required_sdk_archives(self):
        packages = {}
        lines = []
        for name, path in ARCHIVES.items():
            expected = archive_proof(Path(path).read_bytes(), name)
            self.report['artifacts'][path] = expected['sha256']
            packages[name] = dict(status='compatible')
            for stage in ('before', 'after'):
                packages[name][stage] = dict(**expected, sourceSHA256='a' * 64, lockSHA256='b' * 64)
                lines.append(f'PASS archive {name} {stage} npm ci, typecheck, build, form, row action, 320px')
        data = dict(packageBase=PACKAGE_BASE, archives=packages)
        log = '\n'.join(lines)

        with patch('release_evidence.subprocess.check_output', side_effect=self.archive_at_revision):
            for installing in (True, False):
                proof = sdk_archives(data, self.report, installing, log)
                self.assertEqual(len(proof['archives']), 4)
                self.assertEqual(sdk_archives(proof, self.report, installing), proof)
                if installing:
                    after = proof['archives'][next(iter(ARCHIVES))]['after']
                    with patch.dict(after, browser=False):
                        self.assertRaises(Invalid, sdk_archives, proof, self.report, True)
                for name in ARCHIVES:
                    missing = {k: v for k, v in packages.items() if k != name}
                    with patch.dict(data, archives=missing):
                        self.assertRaises(Invalid, sdk_archives, data, self.report, installing, log)
                    after = packages[name]['after']
                    keys = ['version', 'sha256']
                    if installing:
                        keys.extend(['integrity', 'installedSHA256', 'installedFiles', 'sourceSHA256', 'lockSHA256'])
                    for key in keys:
                        with self.subTest(package=name, key=key), patch.dict(after, {key: ''}):
                            self.assertRaises(Invalid, sdk_archives, data, self.report, installing, log)
            self.assertRaises(Invalid, sdk_archives, data, self.report, True, '\n'.join(lines[:-1]))
            with patch.dict(data, packageBase='a'):
                self.assertRaises(Invalid, sdk_archives, data, self.report, True, log)

    def test_offline_report_requires_both_clients_and_server(self):
        log = ''
        for client in ('react', 'vue'):
            log += f'--- PASS: TestReportRestart/{client} (1s)\n'
            log += f'{client}: 7 days → 30 days → reload → 7 days, denied access, external requests: 0\n'
            log += 'report restored from SQLite, outbound attempts after restart: 0\n'
            log += f'--- PASS: TestConnectionsBrowser/{client} (1s)\n'
            log += f'{client}: scoped GA4 and Search Console, role revocation, separate consent and reconnection passed\n'
        self.assertEqual(analytics_restart(log)['outboundAfterRestart'], 0)
        for marker in ('react:', 'Restart/vue', 'outbound attempts', 'external requests: 0', 'Browser/react', 'consent'):
            self.assertRaises(Invalid, analytics_restart, log.replace(marker, '', 1))

    def test_video_and_component_proofs_are_not_optional(self):
        log = '--- PASS: TestVideoRuntimeFlagOnSharedBinary (1s)\n--- PASS: TestVideoAcrossProcessRestart (1s)'
        for target in ('products', 'messages', 'sellers'):
            for client in ('react', 'vue'):
                log += f'\n    --- PASS: TestVideoAcrossProcessRestart/{target}/{client} (1s)'
        self.assertEqual(len(video_restarts(log)), 6)
        self.assertRaises(Invalid, video_restarts, log.replace('sellers/vue', 'products/vue'))
        log = '--- PASS: TestGeneratedComponentPolicies (1s)'
        for client in ('react', 'vue'):
            log += f'\n--- PASS: TestComponentPolicies/{client} (1s)\n[typecheck:extensions] passed'
        self.assertRaises(Invalid, validate, 'test-generated-components', log, self.directory, self.report)
        log += '\n--- PASS: TestGeneratedComponentsWithBundledSDK (1s)'
        self.assertTrue(validate('test-generated-components', log, self.directory, self.report)['bundledSDK'])

    def test_both_clients_must_link_and_recover_from_sso_outages(self):
        rows = []
        for client in ('react', 'vue'):
            rows.append('--- PASS: TestAuthHubBrowser (1s)')
            rows.extend(f'✓ {i} [{client}] › sso.spec.js:1:1 › authentication' for i in range(1, 4))
            for scenario, name in (('links', 'TestSSOProvidersBrowser'), ('outage', 'TestSSOAvailabilityBrowser')):
                rows.append(f'✓ 1 [{client}] › providers.spec.js:1:1 › @{scenario}')
                rows.append(f'PASS multi-provider SSO /office {client} @{scenario}')
                rows.append(f'--- PASS: {name} (1s)')
        log = '\n'.join(rows)
        result = validate('test-sso', log, self.directory, self.report)
        self.assertEqual(result['casesPerClient'], 5)
        for marker in ('vue @outage', 'react @links', '--- PASS: TestSSOAvailabilityBrowser', '[vue] › providers.spec.js'):
            self.assertRaises(Invalid, validate, 'test-sso', log.replace(marker, '', 1), self.directory, self.report)

    def test_section_counts(self):
        row = 'sqlite     | PASS (7/7)                   | PASS (7/7)'
        skipped = [engine + '   | SKIPPED (unselected)         | SKIPPED (unselected)' for engine in ('postgres', 'mysql')]
        header = '=== Flint SQL Matrix Summary (suite: sections) ==='
        log = '\n'.join([header, row, *skipped, 'Result: 2/2 selected cells passed (0 failed, 0 not run, 4 unselected).'])
        self.assertEqual(section_counts(log), {'react': 7, 'vue': 7})
        self.assertEqual(section_counts(log.replace('7/7', '11/11')), {'react': 11, 'vue': 11})
        self.assertEqual(section_counts(log + '\n' + log.replace('sections', 'action-forms')), {'react': 7, 'vue': 7})
        for invalid in (
            log.replace('sections', 'action-forms'), log.split('Result:')[0], log + '\n' + log,
            header + '\n' + log.replace('sections', 'action-forms'),
            log.replace('2/2 selected', '1/2 selected'),
            log.replace('7/7', '6/6'), log.replace('7/7', '7/8', 1),
            log.replace('7/7', '8/8', 1), log.replace('PASS (7/7)', 'NOT RUN', 1),
            log.replace('sqlite', 'postgres', 1), log.replace('postgres', row + '\npostgres', 1),
            log.replace('| PASS (7/7)', '', 1),
        ):
            with self.subTest(log=invalid):
                self.assertRaises(Invalid, section_counts, invalid)

    def test_both_clients_and_storage_modes_are_required(self):
        stages = extension_stages()
        evidence = panel_extensions(stages)
        self.assertEqual(evidence['browser']['wizard']['vue'], 6)
        self.assertEqual(evidence['browser']['inspector'], {'react': 3, 'vue': 3})
        self.assertNotIn('site credentials', json.dumps(evidence))
        for client in ('react', 'vue'):
            self.assertEqual(evidence['inspector'][client], ['siteSessionDenied', 'separateSQL', 'revocation'])
            prefix = f'[{client}] › tests/inspector.spec.js:3:1 › '
            for line in stages['check-browser-INSPECTOR'].splitlines():
                if prefix in line:
                    with self.subTest(line=line), self.assertRaises(Invalid):
                        panel_extensions({name: log.replace(line, '') for name, log in stages.items()})
        for item in ('[react]', '[vue]', 'mode=basic', 'export=False', 'model-fields.spec.js',
                     'Back denies the field map', 'restores one staff draft', 'memory-only steps'):
            self.assertRaises(Invalid, panel_extensions, {k: v.replace(item, 'missing') for k, v in stages.items()})
        stages['check-browser-WIZARD'], stages['check-browser-WIZARD_DRAFTS'] = (
            stages['check-browser-WIZARD_DRAFTS'], stages['check-browser-WIZARD'])
        self.assertRaises(Invalid, panel_extensions, stages)

    def test_upgrade_cells(self):
        data = self.upgrade_proof(LEGACY_SSO_BASE)
        rows = data['cells']
        rows[0]['secret'] = 'private'
        self.report.update(base=LEGACY_SSO_BASE, baseTag='unrelated')
        self.assertNotIn('private', json.dumps(upgrades(data, self.report)))
        for change in ({'status': 'skipped'}, {'revoked': False}, {'client': 'vue'}, {'restore': False}, {'sso': {}},
                       {'optional': {}}, {'optional': dict(rows[0]['optional'], drafts=False)}):
            with patch.dict(rows[0], change):
                self.assertRaises(Invalid, upgrades, data, self.report)
        self.report.update(base=BASELINE, baseTag=None)
        data['from'] = BASELINE
        self.assertRaises(Invalid, upgrades, data, self.report)
        for row in rows:
            row['sso']['source'] = 'providers'
        self.assertEqual(len(upgrades(data, self.report)['cells']), 6)
        rows.pop()
        self.assertRaises(Invalid, upgrades, data, self.report)

    def test_rc1_requires_complete_mcp_evidence_in_each_cell(self):
        data = self.upgrade_proof(RC1)
        self.report.update(base=RC1)
        self.assertRaises(Invalid, upgrades, data, self.report)
        for row in data['cells']:
            row['mcp'] = dict(personalKey=True, remoteGrant=True, lifetimeDays=30, pendingReplay=True,
                              restored=True, externalProvider=False)
        checked = upgrades(data, self.report)
        self.assertEqual([cell['mcp'] for cell in checked['cells']], [row['mcp'] for row in data['cells']])
        for row in data['cells']:
            for key, value in row['mcp'].copy().items():
                with patch.dict(row['mcp'], {key: 7 if key == 'lifetimeDays' else not value}):
                    self.assertRaises(Invalid, upgrades, data, self.report)

    def test_recheck_upgrade_paths_even_with_matching_file_hash(self):
        distinct = 'a9e49f4a58a4f15c4de3a5eadffe4b19b7d4c3e7'
        self.report['upgradeSources'] = [dict(commit=BASELINE, tag=None), dict(commit=distinct, tag=None)]
        row = next(row for row in self.rows if row['name'] == 'test-upgrade-matrix')
        proof = self.directory / row['evidence'][0]
        first = self.upgrade_proof(BASELINE)
        partial = self.upgrade_proof(distinct)
        partial['cells'][1]['optional']['restored'] = False
        with patch('release_evidence.subprocess.check_output', side_effect=self.archive_at_revision):
            for paths in ([first], [first, first], [first, partial]):
                gate.write(proof, dict(name=row['name'], commit='a', result=dict(paths=paths)))
                row['sha256'] = hashlib.sha256(proof.read_bytes()).hexdigest()
                self.assertRaises(Invalid, gate.verify_files, self.report, self.directory)

    def test_filtered_coverage(self):
        row = dict(passedTopLevel=1, skipped=[{'test': 'github.com/assurrussa/flint/TestHTTPProfile',
                                              'reason': 'private'}])
        data = dict(mode='root', commit='a', dirty=False, redisFanout=False, modules={'.': row},
                    statements=dict(meetsTarget=True, covered=85, total=100))
        self.assertNotIn('private', json.dumps(coverage('root', data, 'a')))
        row['skipped'][0]['test'] = 'TestBackgroundImportWorkerRestart'
        self.assertRaises(Invalid, coverage, 'root', data, 'a')

    def test_complete_stage_timings_without_private_data(self):
        stages = {name: dict(status='pass', startSeconds=0, seconds=1, log='secret') for name in gate.CHECK_STAGES}
        data = dict(jobs=3, seconds=10, stages=stages)
        self.assertNotIn('secret', json.dumps(stage_timings(data)))
        for bad in (dict(status='fail'), dict(seconds=float('nan')), dict(startSeconds=11)):
            with self.subTest(bad=bad), patch.dict(stages['test-integration-db'], bad):
                self.assertRaises(Invalid, stage_timings, data)
        del stages['test-clean-consumer']
        self.assertRaises(Invalid, stage_timings, data)

    def test_no_host_fixtures(self):
        with patch.dict(os.environ, {'FLINT_TEST_MYSQL_URL': 'private', 'GOFLAGS': '-run=^none$',
                                    'FLINT_TEST_FIXTURE_BIN': 'stale', 'FLINT_TEST_SERIAL': '1',
                                    'MAKEFLAGS': '-n', 'DATABASE_URL': 'private'}):
            env = gate.environment(self.report, Path('.'))
            self.assertEqual(env['FLINT_TEST_SERIAL'], '1')
            for key in ('FLINT_TEST_MYSQL_URL', 'FLINT_TEST_FIXTURE_BIN', 'GOFLAGS', 'MAKEFLAGS', 'DATABASE_URL'):
                self.assertNotIn(key, env)

    def test_environment_preserves_shared_caches_and_caps_nested_check_all(self):
        with patch.dict(os.environ, {'GOLANGCI_LINT_CACHE': '/tmp/lint-cache'}, clear=False):
            os.environ.pop('GOCACHE', None)
            os.environ.pop('GOMODCACHE', None)
            os.environ.pop('FLINT_CHECK_JOBS', None)
            os.environ.pop('FLINT_INNER_WORKERS', None)
            os.environ.pop('FLINT_TEST_SERIAL', None)
            with patch.object(gate, '_host_go_caches', return_value=('/tmp/go-build', '/tmp/go-mod')):
                env = gate.environment(self.report, Path('.'), name='check-all')
                cov_env = gate.environment(self.report, Path('.'), name='coverage-all')
            self.assertEqual(env['GOENV'], 'off')
            self.assertEqual(env['GOCACHE'], '/tmp/go-build')
            self.assertEqual(env['GOMODCACHE'], '/tmp/go-mod')
            self.assertEqual(env['GOLANGCI_LINT_CACHE'], '/tmp/lint-cache')
            self.assertIn(int(env['FLINT_CHECK_JOBS']), (2, 3))
            self.assertEqual(env['FLINT_INNER_WORKERS'], '2')
            self.assertEqual(cov_env['FLINT_INNER_WORKERS'], '2')

    @staticmethod
    def _build_ui_fixture(root, sdk_version, fingerprint, extra_content=b'export default 1;\n',
                          asset_hash='a' * 64, manifest_extra=None):
        for client in ('react', 'vue'):
            dist_dir = root / 'ui' / 'dist' / client
            dist_dir.mkdir(parents=True, exist_ok=True)
            manifest = {
                'client': client,
                'sdkVersion': sdk_version,
                'contract': PINS['contract'],
                'sdkFingerprint': fingerprint,
                'assetHashes': {'app.js': asset_hash},
            }
            if manifest_extra:
                manifest.update(manifest_extra)
            (dist_dir / 'flint-manifest.json').write_text(json.dumps(manifest))
            (dist_dir / 'app.js').write_bytes(b'console.log(1);')
            (dist_dir / 'style.css').write_bytes(b'body{}')

            for suffix in ('', '-components'):
                pkg = f'flint-{client}{suffix}'
                pkg_dir = root / 'ui' / 'packages' / pkg
                pkg_dir.mkdir(parents=True, exist_ok=True)
                meta = {'name': f'@assurrussa/{pkg}', 'version': sdk_version}
                if not suffix:
                    meta['flint'] = {'sdkVersion': sdk_version, 'sdkFingerprint': fingerprint, 'contract': PINS['contract']}
                pkg_bytes = (json.dumps(meta, indent=2) + '\n').encode()
                (pkg_dir / 'package.json').write_bytes(pkg_bytes)

                sdk_dir = root / 'ui' / 'sdk'
                sdk_dir.mkdir(parents=True, exist_ok=True)
                with tarfile.open(sdk_dir / f'{pkg}.tgz', 'w:gz') as tf:
                    for rel, payload in (('package/package.json', pkg_bytes), ('package/index.js', extra_content)):
                        info = tarfile.TarInfo(rel)
                        info.size = len(payload)
                        tf.addfile(info, io.BytesIO(payload))

    def test_candidate_rc_and_expected_sdk_version(self):
        self.assertEqual(gate.expected_sdk_version('published', 'v1.0.0-rc.3'), '1.0.0-rc.3')
        self.assertEqual(gate.expected_sdk_version('published', 'v1.0.0'), '1.0.0')
        self.assertEqual(gate.expected_sdk_version('local', None, '3'), '1.0.0-rc.3')
        self.assertEqual(gate.expected_sdk_version('local', None, 'v1.0.0-rc.3'), '1.0.0-rc.3')
        self.assertEqual(gate.expected_sdk_version('local', None, None), '1.0.0')

        with patch.dict(os.environ, {'FLINT_RELEASE_MODE': 'local', 'FLINT_CANDIDATE_RC': '3'}, clear=True), \
             patch.object(gate, 'identity', return_value=dict(commit='a', tree='tree', dirty=False)), \
             patch.object(gate, 'artifacts', return_value={}), \
             patch.object(gate, 'content_proof', return_value={'uiTree': 'u'}), \
             patch.object(gate, 'versions', return_value={'sdk': '1.0.0-rc.3'}) as versions_mock, \
             patch.object(gate, 'comparison', return_value=('b', None)), \
             patch.object(gate, 'upgrade_sources', return_value=[(BASELINE, None)]), \
             patch.object(gate, 'git', return_value='v1.0.0-rc.1'):
            report = {'checks': []}
            gate.initialize(report)
            self.assertEqual(report['candidateRC'], '3')
            self.assertEqual(report['rehearsalVersions'][MODULE], 'v1.0.0-rc.3')
            self.assertEqual(report['rehearsalVersions'][MODULE + '/integrations/mcp'], 'v0.1.0-rc.3')
            versions_mock.assert_called_once_with('1.0.0-rc.3')
            env = gate.environment(report, Path('.'))
            self.assertEqual(env['FLINT_SDK_VERSION'], '1.0.0-rc.3')
            self.assertEqual(env['FLINT_CANDIDATE_RC'], '3')

        with patch.dict(os.environ, {'FLINT_RELEASE_MODE': 'published', 'FLINT_RELEASE': 'v1.0.0-rc.3',
                                     'FLINT_CANDIDATE_RC': '3'}, clear=True), \
             patch.object(gate, 'identity', return_value=dict(commit='a', tree='tree', dirty=False)):
            self.assertRaisesRegex(Invalid, 'Cannot select a local candidate RC in published mode',
                                   gate.initialize, {'checks': []})

        with patch.dict(os.environ, {'FLINT_RELEASE_MODE': 'local', 'FLINT_RC_REPORT': '/tmp/rc-report.json',
                                     'FLINT_CANDIDATE_RC': '3'}, clear=True), \
             patch.object(gate, 'identity', return_value=dict(commit='a', tree='tree', dirty=False)):
            self.assertRaisesRegex(Invalid, 'Cannot combine local candidate RC selection with stable promotion',
                                   gate.initialize, {'checks': []})

        with patch.dict(os.environ, {'FLINT_RELEASE_MODE': 'local', 'FLINT_CANDIDATE_RC': '1'}, clear=True), \
             patch.object(gate, 'identity', return_value=dict(commit='a', tree='tree', dirty=False)), \
             patch.object(gate, 'comparison', return_value=('b', None)), \
             patch.object(gate, 'upgrade_sources', return_value=[(BASELINE, None)]), \
             patch.object(gate, 'git', return_value='v1.0.0-rc.1'):
            self.assertRaisesRegex(Invalid, 'greater than existing rc.1', gate.initialize, {'checks': []})

        published_rc = dict(self.report, mode='published', tag='v1.0.0-rc.3',
                            requestedAdapters=dict.fromkeys(gate.ADAPTERS, 'v0.1.0-rc.3'))
        with patch.dict(os.environ, {'FLINT_CANDIDATE_RC': '3'}, clear=False):
            env = gate.environment(published_rc, Path('.'))
            self.assertEqual(env['FLINT_SDK_VERSION'], '1.0.0-rc.3')
            self.assertNotIn('FLINT_CANDIDATE_RC', env)

        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            self._build_ui_fixture(root, '1.0.0-rc.3', 'fp-rc3')
            for pkg in ('react', 'vue', 'typescript', 'vite'):
                p = root / 'ui' / 'node_modules' / pkg
                p.mkdir(parents=True, exist_ok=True)
                (p / 'package.json').write_text(json.dumps({'version': '1.0.0'}))
            pw = root / 'examples' / 'starter' / 'web' / 'node_modules' / '@playwright/test'
            pw.mkdir(parents=True, exist_ok=True)
            (pw / 'package.json').write_text(json.dumps({'version': '1.0.0'}))
            cwd = os.getcwd()
            try:
                os.chdir(root)
                with patch.object(gate, 'output', side_effect=[
                    f"go version {PINS['go']} darwin/arm64",
                    PINS['laravel'],
                    f"v{PINS['nodeMajor']}.0.0",
                    '10.0.0',
                ]):
                    tools = gate.versions('1.0.0-rc.3')
                    self.assertEqual(tools['sdk'], '1.0.0-rc.3')
                with patch.object(gate, 'output', side_effect=[
                    f"go version {PINS['go']} darwin/arm64",
                    PINS['laravel'],
                    f"v{PINS['nodeMajor']}.0.0",
                    '10.0.0',
                ]):
                    self.assertRaisesRegex(Invalid, 'Unexpected client, SDK or protocol', gate.versions, '1.0.0')
            finally:
                os.chdir(cwd)

    def test_content_proof_promotion_and_tamper(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            cwd = os.getcwd()
            try:
                os.chdir(root)
                with patch.object(gate, 'git', return_value='ui-tree-sha'), \
                     patch('release_check.subprocess.check_output', return_value=b'{"scaffold":true}'):
                    self._build_ui_fixture(root, '1.0.0-rc.3', 'fp-rc3')
                    proof_rc = gate.content_proof('commit-rc')

                    self._build_ui_fixture(root, '1.0.0', 'fp-stable')
                    proof_stable = gate.content_proof('commit-stable')
                    self.assertEqual(proof_rc, proof_stable)

                    self._build_ui_fixture(root, '1.0.0', 'fp-stable', extra_content=b'export default 2;\n')
                    self.assertNotEqual(gate.content_proof('commit-stable'), proof_rc)

                    self._build_ui_fixture(root, '1.0.0', 'fp-stable', asset_hash='b' * 64)
                    self.assertNotEqual(gate.content_proof('commit-stable'), proof_rc)

                    self._build_ui_fixture(root, '1.0.0', 'fp-stable')
                    (root / 'ui' / 'packages' / 'flint-react' / 'package.json').write_text('{"tampered":true}')
                    self.assertRaisesRegex(Invalid, 'Staged package.json mismatch', gate.content_proof, 'commit-stable')

                    self._build_ui_fixture(root, '1.0.0', 'fp-stable')
                    rc_report_path = root / 'rc-report.json'
                    label = 'v1.0.0-rc.3'
                    versions = {MODULE: label, **{path: 'v0.1.0-rc.3' for path in gate.ADAPTERS.values()}}
                    rc_report = dict(
                        self.report,
                        mode='published',
                        tag=label,
                        passed=True,
                        pins=PINS,
                        artifacts={'ui/sdk/flint-react.tgz': '0' * 64},
                        contentProof=proof_rc,
                        requestedAdapters=dict.fromkeys(gate.ADAPTERS, 'v0.1.0-rc.3'),
                        adapterCommits=dict.fromkeys(gate.ADAPTERS.values(), 'a' * 40),
                        versions={'sdk': '1.0.0-rc.3', 'modules': versions},
                    )
                    for row in rc_report['checks']:
                        proof_file = root / row['evidence'][0]
                        result = {'count': 1}
                        if row['name'] == 'check-all':
                            result = self.full
                        if row['name'] == 'test-upgrade-matrix':
                            result = dict(paths=[self.upgrade_proof(sha) for sha in dict.fromkeys((BASELINE, CHECKPOINT))])
                        elif row['name'] in ('check-api', 'test-api-consumers'):
                            packages = {}
                            for name, archive in self.archives.items():
                                p = {**archive, 'version': '1.0.0-rc.3', 'sourceSHA256': 'a' * 64,
                                     'lockSHA256': 'b' * 64, 'browser': True}
                                packages[name] = dict(status='compatible', before=p, after=p)
                            result = dict(packageBase=PACKAGE_BASE, archives=packages)
                        elif row['name'] == 'test-first-login':
                            result = dict(version=label)
                        elif row['name'] == 'test-integrations':
                            result = dict(versions=versions, published=True, adapterCommits=rc_report['adapterCommits'])
                        gate.write(proof_file, dict(name=row['name'], commit='a', result=result))
                        row['sha256'] = hashlib.sha256(proof_file.read_bytes()).hexdigest()
                    # Ensure after sha256 matches rc_report['artifacts'] for untracked historical archives.
                    rc_report['artifacts'] = {path: self.archives[name]['sha256'] for name, path in ARCHIVES.items()}
                    gate.write(rc_report_path, rc_report)

                    stable_candidate = dict(base='a', baseTag=label, commit='c', mode='published', tag='v1.0.0')

                    def resolve_git(*args):
                        if args == ('rev-parse', 'a^{tree}'):
                            return 'tree'
                        if args == ('rev-parse', 'a:ui') or args == ('rev-parse', 'c:ui'):
                            return 'ui-tree-sha'
                        return 'a' * 40

                    def fake_check_output(cmd, **kwargs):
                        if cmd[:2] == ['git', 'show'] and 'ui/scaffold/' in cmd[2]:
                            return b'{"scaffold":true}'
                        if cmd[:3] == ['git', 'rev-parse', '--verify'] and cmd[3].endswith(':ui'):
                            return 'ui-tree-sha\n'
                        raise subprocess.CalledProcessError(1, cmd)

                    with patch.dict(os.environ, FLINT_RC_REPORT=str(rc_report_path)), \
                         patch.object(gate, 'git', side_effect=resolve_git), \
                         patch('release_evidence.subprocess.check_output', side_effect=fake_check_output):
                        gate.verify_rc(stable_candidate)

                        gate.write(rc_report_path, dict(rc_report, contentProof=None))
                        self.assertRaisesRegex(Invalid, 'RC content proof changed', gate.verify_rc, stable_candidate)

                        bad_proof = dict(proof_rc, manifests=dict(proof_rc['manifests'], react='f' * 64))
                        gate.write(rc_report_path, dict(rc_report, contentProof=bad_proof))
                        self.assertRaisesRegex(Invalid, 'RC content proof changed', gate.verify_rc, stable_candidate)

                        gate.write(rc_report_path, rc_report)
                        with patch.object(gate, 'git', side_effect=lambda *args: 'other-ui' if args == ('rev-parse', 'c:ui') else resolve_git(*args)):
                            self.assertRaisesRegex(Invalid, 'UI sources changed since RC', gate.verify_rc, stable_candidate)
            finally:
                os.chdir(cwd)

    def test_sdk_archives_historical_untracked_tgz(self):
        packages = {}
        for name, path in ARCHIVES.items():
            expected = {**self.archives[name], 'version': '1.0.0-rc.9'}
            self.report['artifacts'][path] = expected['sha256']
            packages[name] = dict(status='compatible')
            for stage in ('before', 'after'):
                packages[name][stage] = {**expected, 'sourceSHA256': 'a' * 64, 'lockSHA256': 'b' * 64, 'browser': True}
        data = dict(packageBase=PACKAGE_BASE, archives=packages)
        historical_report = dict(self.report, versions={'sdk': '1.0.0-rc.9'})

        def git_side_effect(cmd, **kwargs):
            if cmd[:2] == ['git', 'show']:
                raise subprocess.CalledProcessError(1, cmd)
            if cmd[:3] == ['git', 'rev-parse', '--verify']:
                return 'same-ui-tree\n'
            raise AssertionError(f'Unexpected command: {cmd}')

        # Even when base_ui == head_ui and CWD .tgz files exist with a different version,
        # historical=True must not read CWD .tgz or fail on git show CalledProcessError.
        with patch('release_evidence.subprocess.check_output', side_effect=git_side_effect):
            first = next(iter(ARCHIVES))
            with patch.object(Path, 'is_file', side_effect=AssertionError('Read current SDK')):
                for installing in (True, False):
                    proof = sdk_archives(data, historical_report, installing, historical=True)
                    self.assertEqual(len(proof['archives']), 4)
                    for key, value in (('version', '999.0.0'), ('sha256', '0' * 64)):
                        with self.subTest(installing=installing, key=key), patch.dict(packages[first]['before'], {key: value}):
                            self.assertRaises(Invalid, sdk_archives, data, historical_report, installing, None, True)
                for key, value in (('integrity', 'sha512-AAAA'), ('installedSHA256', '0' * 64), ('installedFiles', 99999)):
                    with self.subTest(key=key), patch.dict(packages[first]['before'], {key: value}):
                        self.assertRaisesRegex(Invalid, 'Changed installation', sdk_archives,
                                               data, historical_report, True, None, True)
            with patch.dict(packages[first]['after'], version='1.0.0'):
                self.assertRaisesRegex(Invalid, 'Incorrect SDK proof',
                                       sdk_archives, data, historical_report, True, None, True)
            with patch.dict(historical_report['artifacts'], {ARCHIVES[first]: '0' * 64}):
                self.assertRaisesRegex(Invalid, 'Changed SDK archive',
                                       sdk_archives, data, historical_report, False, None, True)

            # Without historical=True, git show failure on `after` fails if CWD file is missing.
            with patch('release_evidence.Path.is_file', return_value=False):
                self.assertRaisesRegex(Invalid, 'Missing SDK archive at after',
                                       sdk_archives, data, historical_report, True, None, False)

        # Different source trees may legitimately have different versions and digests.
        def different_ui(cmd, **kwargs):
            if cmd[:3] == ['git', 'rev-parse', '--verify']:
                return cmd[3] + '\n'
            return git_side_effect(cmd, **kwargs)

        with patch('release_evidence.subprocess.check_output', side_effect=different_ui), \
             patch.dict(packages[first]['before'], version='1.0.0-rc.8', sha256='0' * 64, lockSHA256='c' * 64):
            sdk_archives(data, historical_report, True, historical=True)
            with patch.dict(historical_report, versions={}):
                self.assertRaisesRegex(Invalid, 'Missing historical SDK version', sdk_archives,
                                       data, historical_report, True, None, True)


if __name__ == '__main__':
    unittest.main()
