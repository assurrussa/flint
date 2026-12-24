"""Offline controls for the consolidated pre-publication evidence."""
import json
from pathlib import Path
import re
import tempfile
import unittest
from unittest.mock import patch

import check_all
import ci_scope
import verify_release as verify
from release_evidence import Invalid
from release_modules import CORE
from release_policy import PINS, SERIES


class VerificationTests(unittest.TestCase):
    def test_ci_checks_share_one_pinned_runtime_and_local_entry_points(self):
        workflow = (verify.ROOT / '.github/workflows/fast.yml').read_text()
        jobs = workflow.split('\njobs:\n')[1]
        self.assertEqual(re.findall(r'^  ([\w-]+):$', jobs, re.M), ['checks'])
        setup = re.search(r'uses: actions/setup-node@[0-9a-f]{40}.*\n        with:\n          node-version: 24$', jobs, re.M)
        self.assertIsNotNone(setup)
        exports = 'go list -mod=readonly -deps -test -export ./... > /dev/null'
        lint = 'FLINT_TEST_SERIAL=1 make lint'
        assets = 'python3 -B scripts/test_flint_assets.py'
        self.assertNotIn('continue-on-error', jobs)
        steps = jobs.split('      - name:')
        for name, command in (('code', 'npm --prefix ui ci'), ('code', 'FLINT_INNER_WORKERS=1 make check-fast'),
                              ('code', 'make lint-install'), ('code', 'FLINT_TEST_SERIAL=1 make fmt-check vet'),
                              ('code', exports), ('code', lint), ('code', 'python3 -B scripts/test-fast.py --boundary-only'),
                              ('scripts', 'make check-scripts'), ('assets', 'make ui-build test-ui'), ('assets', assets),
                              ('docs', 'make docs-deps docs-check-links')):
            pattern = r'^ +(?:run: )?' + re.escape(command) + r'$'
            matches = [step for step in steps if re.search(pattern, step, re.M)]
            self.assertEqual(len(matches), 1, command)
            self.assertEqual(re.findall(r'^        if: (.*)$', matches[0], re.M),
                             [f"steps.scope.outputs.{name} != 'false'"], command)
            self.assertGreater(jobs.index(command), setup.end())
        self.assertLess(jobs.index(exports), jobs.index(lint))
        self.assertLess(jobs.index('make ui-build test-ui'), jobs.index(assets))
        self.assertLess(jobs.index(assets), jobs.index('make check-scripts'))
        for command in ('make check-all', 'make verify-release', 'make test-integration-db',
                        'npm --prefix ui run check', 'upload-artifact', 'download-artifact', 'secrets.', ': write'):
            self.assertNotIn(command, jobs)
        docs = (verify.ROOT / '.github/workflows/docs.yml').read_text()
        self.assertNotIn('  pull_request:', docs)
        self.assertNotIn('  push:', docs)
        self.assertIn('  workflow_dispatch:', docs)
        self.assertIn("inputs.publish && github.ref == 'refs/heads/main'", docs)

    def test_ci_scope_handles_mixed_changes_renames_and_unknown_bases(self):
        def selected(paths):
            return {name for name, required in ci_scope.scope(paths).items() if required}

        everything = {'code', 'assets', 'scripts', 'docs'}
        for paths, expected in ((['panel.go'], {'code'}), (['ui/src/shared/editor.ts'], {'code', 'assets'}),
                                (['scripts/test_runners.py'], {'code', 'scripts', 'assets'}),
                                (['testdata/release/versions.json'], {'code', 'scripts', 'assets'}),
                                (['testdata/release/optional.json'], {'code', 'scripts', 'assets'}),
                                (['examples/starter/web/test-server.sh'], {'code', 'scripts', 'assets'}),
                                (['examples/starter/README.md', 'site/content.mjs'], {'docs'}),
                                (['docs/ru/installation.md', 'ui/tools/check.mjs'], everything),
                                (['.github/workflows/fast.yml'], everything), (['Makefile'], everything),
                                ([], everything)):
            self.assertEqual(selected(paths), expected)
        for base in ('', '0' * 40, '--help'):
            self.assertEqual(selected(ci_scope.changed_paths(base)), everything)
        with patch('ci_scope.subprocess.run') as run:
            run.return_value.returncode = 1
            self.assertEqual(selected(ci_scope.changed_paths('1' * 40)), everything)
            run.return_value.returncode = 0
            run.return_value.stdout = b'ui/src/old.ts\0docs/new\nfile.md\0'
            self.assertEqual(selected(ci_scope.changed_paths('1' * 40)), {'code', 'assets', 'docs'})
            self.assertIn('--no-renames', run.call_args.args[0])

    def test_go_dry_run_cannot_stage_assets_or_run_full_checks(self):
        with patch.dict(verify.os.environ, GOENV='off', GOFLAGS='-n'), \
                patch('sys.argv', ['verify_release.py', '--build-only']), patch('verify_release.build_assets') as build:
            for run in (verify.main, lambda: check_all.main(False), lambda: check_all.main(True)):
                with self.assertRaisesRegex(SystemExit, 'GOFLAGS -n'):
                    run()
            build.assert_not_called()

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
