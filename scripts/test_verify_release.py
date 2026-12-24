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
        self.assertIn("cancel-in-progress: ${{ github.ref != 'refs/heads/main' }}", workflow)
        for match in re.finditer(r'uses:\s*([^\s]+)', workflow):
            self.assertRegex(match.group(1), r'^[^@]+@[0-9a-f]{40}$', match.group(1))
        jobs = workflow.split('\njobs:\n')[1]
        expected_jobs = [
            'scope',
            'go-test-core',
            'go-test-starter',
            'go-test-integrations',
            'go-lint-core',
            'go-lint-starter',
            'go-lint-integrations',
            'ui',
            'scripts',
            'docs',
        ]
        self.assertEqual(re.findall(r'^  ([\w-]+):$', jobs, re.M), expected_jobs)
        self.assertNotIn('continue-on-error', jobs)
        for command in ('make check-all', 'make verify-release', 'make test-integration-db',
                        'npm --prefix ui run check', 'upload-artifact', 'download-artifact', 'secrets.', ': write'):
            self.assertNotIn(command, jobs)

        blocks = {}
        parts = re.split(r'^  ([\w-]+):$', jobs, flags=re.M)
        for name, body in zip(parts[1::2], parts[2::2]):
            blocks[name] = body

        for name in ('ui', 'scripts', 'docs'):
            self.assertRegex(
                blocks[name],
                re.compile(r'uses: actions/setup-node@[0-9a-f]{40}.*\n        with:\n          node-version: 24$', re.M),
            )
        for name in expected_jobs[1:]:
            self.assertRegex(
                blocks[name],
                re.compile(
                    r'uses: actions/setup-go@[0-9a-f]{40}.*\n        with:\n          go-version-file: go\.mod\n          cache: false$',
                    re.M,
                ),
            )

        self.assertIn("if: needs.scope.outputs.go_core == 'true'", blocks['go-test-core'])
        self.assertIn("if: needs.scope.outputs.go_starter == 'true'", blocks['go-test-starter'])
        self.assertIn("if: needs.scope.outputs.go_integrations != ''", blocks['go-test-integrations'])
        self.assertIn("if: needs.scope.outputs.go_core == 'true'", blocks['go-lint-core'])
        self.assertIn("if: needs.scope.outputs.go_starter == 'true'", blocks['go-lint-starter'])
        self.assertIn("if: needs.scope.outputs.go_integrations != ''", blocks['go-lint-integrations'])
        self.assertIn("if: needs.scope.outputs.assets == 'true'", blocks['ui'])
        self.assertIn("if: needs.scope.outputs.scripts == 'true'", blocks['scripts'])
        self.assertIn("if: needs.scope.outputs.docs == 'true'", blocks['docs'])

        self.assertIn('run: python3 -B scripts/test-fast.py', blocks['go-test-core'])
        self.assertIn('run: python3 -B scripts/test-fast.py --boundary-only', blocks['go-test-core'])
        self.assertIn('run: python3 -B scripts/test-fast.py', blocks['go-test-starter'])
        self.assertIn('run: python3 -B scripts/test-fast.py', blocks['go-test-integrations'])
        self.assertIn(
            "if: needs.scope.outputs.go_core != 'true' && contains(format(',{0},', needs.scope.outputs.go_integrations), ',integrations/analytics,')",
            blocks['go-test-integrations'],
        )
        self.assertIn('run: python3 -B scripts/test-fast.py --boundary-only', blocks['go-test-integrations'])

        for name in ('go-lint-core', 'go-lint-starter', 'go-lint-integrations'):
            self.assertIn('run: make lint-install', blocks[name])
            self.assertIn('run: make fmt-check', blocks[name])
            self.assertIn('run: make lint', blocks[name])
            self.assertIn('run: make vet', blocks[name])
        self.assertNotIn("if: needs.scope.outputs.go_core != 'true'", blocks['go-lint-core'])
        self.assertIn("if: needs.scope.outputs.go_core != 'true'", blocks['go-lint-starter'])
        self.assertIn(
            "if: needs.scope.outputs.go_core != 'true' && needs.scope.outputs.go_starter != 'true'",
            blocks['go-lint-integrations'],
        )

        ui_block = blocks['ui']
        self.assertLess(ui_block.index('npm --prefix ui ci'), ui_block.index('path: ui/node_modules/.cache'))
        self.assertLess(ui_block.index('run: make ui-build'), ui_block.index('run: make test-ui'))
        self.assertLess(ui_block.index('run: make ui-build'), ui_block.index('python3 -B scripts/test_flint_assets.py'))
        self.assertIn("FLINT_UI_INCREMENTAL_TS: '1'", ui_block)

        scripts_block = blocks['scripts']
        self.assertLess(scripts_block.index('run: make ui-build'), scripts_block.index('run: make check-scripts'))

        docs_block = blocks['docs']
        self.assertLess(docs_block.index('actions/setup-go@'), docs_block.index('make docs-deps docs-check-links'))

        docs = (verify.ROOT / '.github/workflows/docs.yml').read_text()
        self.assertNotIn('  pull_request:', docs)
        self.assertNotIn('  push:', docs)
        self.assertIn('  workflow_dispatch:', docs)
        self.assertIn("inputs.publish && github.ref == 'refs/heads/main'", docs)

    def test_ci_scope_handles_mixed_changes_renames_and_unknown_bases(self):
        all_integrations = ','.join(ci_scope.INTEGRATION_MODULES)
        everything = dict(
            go_core=True,
            go_starter=True,
            go_integrations=all_integrations,
            assets=True,
            scripts=True,
            docs=True,
        )
        all_go = dict(
            go_core=True,
            go_starter=True,
            go_integrations=all_integrations,
            assets=False,
            scripts=False,
            docs=False,
        )

        def expected(**overrides):
            result = dict(go_core=False, go_starter=False, go_integrations='', assets=False, scripts=False, docs=False)
            result.update(overrides)
            return result

        cases = (
            (['panel.go'], all_go),
            (['examples/starter/main.go'], expected(go_starter=True)),
            (['integrations/oidc/module.go'], expected(go_starter=True, go_integrations='integrations/oidc')),
            (['integrations/gouploads/module.go'], expected(
                go_starter=True,
                go_integrations='integrations/gouploads,integrations/mediaresizer',
            )),
            (['examples/health/main.go'], expected(go_integrations='examples/health')),
            (['integrations/.gitattributes'], all_go),
            (['ui/src/shared/editor.ts'], expected(assets=True)),
            (['ui/scaffold/react/package.json'], {**all_go, 'assets': True}),
            (['ui/src/native/csrf-native.js'], {**all_go, 'assets': True}),
            (['examples/starter/web/test-server.sh'], expected(assets=True, scripts=True)),
            (['examples/starter/web/testdata/consumer/reviews.go'], expected(go_starter=True, assets=True)),
            (['testdata/release/versions.json'], expected(assets=True, scripts=True)),
            (['testdata/release/optional.json'], expected(assets=True, scripts=True)),
            (['scripts/test_runners.py'], {**all_go, 'assets': True, 'scripts': True}),
            (['.golangci.yml'], all_go),
            (['examples/starter/README.md', 'site/content.mjs'], expected(docs=True)),
            (['docs/ru/installation.md', 'ui/tools/check.mjs'], expected(assets=True, scripts=True, docs=True)),
            (['.github/workflows/fast.yml'], everything),
            (['Makefile'], everything),
            ([], everything),
        )
        for paths, want in cases:
            with self.subTest(paths=paths):
                self.assertEqual(ci_scope.scope(paths), want)
        for base in ('', '0' * 40, '--help'):
            self.assertEqual(ci_scope.scope(ci_scope.changed_paths(base)), everything)
        with patch('ci_scope.subprocess.run') as run:
            run.return_value.returncode = 1
            self.assertEqual(ci_scope.scope(ci_scope.changed_paths('1' * 40)), everything)
            run.return_value.returncode = 0
            run.return_value.stdout = b'ui/src/old.ts\0docs/new\nfile.md\0'
            self.assertEqual(ci_scope.scope(ci_scope.changed_paths('1' * 40)), expected(assets=True, docs=True))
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
        self.assertEqual(verify.version_for({}), sdk + '-rc.4')
        self.assertEqual(verify.version_for({'FLINT_CANDIDATE_RC': '5'}), sdk + '-rc.5')
        self.assertEqual(verify.version_for({'FLINT_RC_REPORT': 'verified'}), sdk)
        for env in ({'FLINT_RC_REPORT': 'proof', 'FLINT_CANDIDATE_RC': '4'},
                    {'VERSION': 'bad'}, {'VERSION': sdk, 'FLINT_CANDIDATE_RC': '4'},
                    {'VERSION': sdk, 'FLINT_SDK_VERSION': sdk + '-rc.4'}):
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
