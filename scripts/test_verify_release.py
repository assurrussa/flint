"""Offline controls for the consolidated pre-publication evidence."""
import json
from pathlib import Path
import re
import tempfile
import unittest
from unittest.mock import patch

import check_all
import verify_release as verify
from release_evidence import Invalid
from release_modules import CORE
from release_policy import PINS, SERIES


class VerificationTests(unittest.TestCase):
    def test_ci_installs_the_same_node_before_ui_and_runner_tests(self):
        workflow = (verify.ROOT / '.github/workflows/fast.yml').read_text()
        jobs = dict(re.findall(r'^  ([\w-]+):\n((?:    .*\n|\n)*)', workflow.split('\njobs:\n')[1], re.M))

        def setup_pin(job, command):
            before, found, _ = jobs[job].partition(command)
            self.assertTrue(found, f'{job} must run {command}')
            setup = re.search(r'^      - uses: actions/setup-node@([0-9a-f]{40})(?: +#.*)?\n'
                              r'        with:\n          node-version: 24$', before, re.M)
            self.assertIsNotNone(setup, f'{job} must install Node 24 before {command}')
            return setup[1]

        self.assertEqual(setup_pin('ui', 'npm --prefix ui ci'), setup_pin('go', 'scripts/test_check_fast.py'))

    def test_ambient_node_filters_fail_before_build_or_evidence(self):
        for key in ('NODE_OPTIONS', 'npm_config_node_options'):
            with patch.dict(verify.os.environ, {key: '--test-only'}, clear=True):
                for func, args in ((check_all.main, (False,)), (verify.gate.run_release, (self.root,)),
                                   (verify.verify, ('1.0.0-rc.3', self.root))):
                    with self.subTest(runner=func.__name__, key=key), self.assertRaisesRegex(SystemExit, key):
                        func(*args)
                self.assertFalse(list(self.root.iterdir()))

    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    def test_single_version(self):
        sdk = PINS['sdk']
        self.assertEqual(verify.version_for({}), sdk + '-rc.3')
        self.assertEqual(verify.version_for({'FLINT_CANDIDATE_RC': '5'}), sdk + '-rc.5')
        self.assertEqual(verify.version_for({'FLINT_RC_REPORT': 'verified'}), sdk)
        for env in ({'FLINT_RC_REPORT': 'proof', 'FLINT_CANDIDATE_RC': '3'},
                    {'VERSION': 'bad'}, {'VERSION': sdk, 'FLINT_CANDIDATE_RC': '3'},
                    {'VERSION': sdk, 'FLINT_SDK_VERSION': sdk + '-rc.3'}):
            self.assertRaises(Invalid, verify.version_for, env)

    def test_build_refuses_to_clean_existing_data(self):
        marker = self.root / 'keep'
        marker.write_text('data')
        self.assertRaises(Invalid, verify.build_assets, self.root)
        self.assertEqual(marker.read_text(), 'data')

    def test_processor_requires_every_phase_on_this_commit(self):
        media = verify.real_media
        data = dict(flint='commit', processor=dict(version=media.VERSION, commit=media.REVISION,
                    tools=dict(ffmpeg='v', vips='v', vipsthumbnail='v')), simulatedJobStates=False,
                    browser='Chromium', runs=[dict(test=t, protocol=p, passed=media.expected_cases(t)[1:])
                    for t, p in ((media.BROWSER, 'per-attempt proof'), (media.RECOVERY, 'per-attempt proof'),
                                 (media.BROWSER, 'legacy HMAC'))])
        verify.verify_processor(data, 'commit')
        self.assertRaises(Invalid, verify.verify_processor, data, 'new')
        data['runs'][1]['passed'].pop()
        self.assertRaises(Invalid, verify.verify_processor, data, 'commit')

    def test_partial_fetch_requires_matching_tag_and_no_newer_release(self):
        versions = {k: v + '-rc.3' for k, v in SERIES.items()}
        report = dict(base='b', baseTag=None, rehearsalVersions=versions, commit='exact', candidateRC='3', promotion=False)
        for oid, newer in [('exact', False), ('conflict', False), ('exact', True)]:
            labels = versions[CORE] + ('\n' + SERIES[CORE] + '-rc.4' if newer else '')
            with patch.object(verify.gate, 'comparison_for', return_value=('b', None)), \
                    patch.object(verify.gate, 'git', side_effect=[labels, oid]):
                if newer or oid != 'exact':
                    with self.assertRaises((Invalid, ValueError)):
                        verify.verified_tags(report, dict(adapterCommits={}))
                else:
                    verify.verified_tags(report, dict(adapterCommits={}))

    def test_newer_rc_blocks_resuming_an_old_promotion(self):
        report = dict(base='a', baseTag='v1.0.0-rc.3', promotion=True)
        with patch.object(verify.gate, 'comparison_for', return_value=('b', 'v1.0.0-rc.4')):
            self.assertRaisesRegex(Invalid, 'comparison changed', verify.verified_tags, report, {})

    def test_incomplete_steps_and_changed_files_cannot_be_published(self):
        head = dict(commit='a', tree='b', dirty=False)
        report = dict(**head, passed=True, pins=PINS, tag=None, versions=dict(sdk='1'), mode='local')
        for f in verify.FILES:
            (self.root / f).write_text(json.dumps(report))
        path = self.root / 'report.json'
        summary = dict(passed=True, sha256=verify.digests(self.root), commit='a', version='1',
                       steps={key: dict(status='pass') for key in verify.STEPS})
        with patch.object(verify.gate, 'identity', return_value=head):
            for method in ('missing', 'fail', 'changed'):
                case = json.loads(json.dumps(summary))
                if method == 'missing':
                    del case['steps']['docs-check']
                if method == 'fail':
                    case['steps']['assets']['status'] = 'fail'
                if method == 'changed':
                    (self.root / 'real-media.json').write_text('{}')
                verify.gate.write(self.root / 'verify.json', case)
                self.assertRaisesRegex(Invalid, 'Incomplete or modified', verify.verify_bundle, path)


if __name__ == '__main__':
    unittest.main()
