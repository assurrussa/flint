"""Offline publication controls. Never contact a registry, Keychain or a Git remote."""
import hashlib
import io
import json
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch
from urllib.error import HTTPError

import local_release as release
from release_candidate import PATCHES, tag
from release_evidence import Invalid
from release_modules import ADAPTERS, CORE, LOCKS, MEDIA, MODULES
from release_policy import PINS, SERIES

VERSIONS = {module: stable + '-rc.3' for module, stable in SERIES.items()}
SDK = VERSIONS[CORE][1:]
HEAD = 'a' * 40
COMMITS = {module: 'b' * 40 for module in ADAPTERS}
REHEARSAL = dict(versions=VERSIONS, adapterCommits=COMMITS,
                 sums={module: dict(Sum='zip', GoModSum='mod') for module in MODULES})
REPORT = dict(passed=True, mode='local', dirty=False, commit=HEAD, pins=PINS, versions=dict(sdk=SDK),
              rehearsalVersions=VERSIONS)


def assets_tree(work):
    for client in ('react', 'vue'):
        dist = work / 'dist' / client
        dist.mkdir(parents=True)
        (dist / 'flint-manifest.json').write_text('{}')
        for filename in ('app.js', 'style.css', 'previous.js'):
            (dist / filename).write_text('old')
    out = work / 'previous'
    release.build_assets_module(work / 'dist', out)
    return ''.join(f'100644 blob {HEAD}\t{path.relative_to(out)}\0' for path in out.rglob('*') if path.is_file())


class LocalReleaseTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.work = Path(tmp.name)
        quiet = patch('sys.stdout', new=io.StringIO())
        quiet.start()
        self.addCleanup(quiet.stop)
        # Prevent a broken test or unexpected call from contacting an external service.
        for name in ('subprocess.run', 'urlopen', 'prepare_candidate'):
            guard = patch('local_release.' + name, side_effect=AssertionError('Unexpected call to ' + name))
            guard.start()
            self.addCleanup(guard.stop)

    def test_actions_have_no_publication_path(self):
        workflow = (release.ROOT / '.github/workflows/release-assets.yml').read_text()
        self.assertIn('make ui-build test-ui', workflow)
        self.assertIn('test -count=1 ./...', workflow)
        for step in ('id-token:', 'npm publish', 'git push', 'secrets.', 'release-publish', '--publish', ': write'):
            self.assertNotIn(step, workflow)

    def test_version_requires_verified_pins_and_exact_channel(self):
        self.assertEqual(release.validate_selection(SDK, REPORT, REHEARSAL), VERSIONS)
        for settings in (dict(passed=False), dict(mode='published'), dict(dirty=True), dict(pins={}),
                         dict(versions=dict(sdk='0.0.0')), dict(rehearsalVersions=SERIES)):
            with self.subTest(settings=settings), self.assertRaises(Invalid):
                release.validate_selection(SDK, dict(REPORT, **settings), REHEARSAL)
        stable = dict(REPORT, versions=dict(sdk=PINS['sdk']), rehearsalVersions=SERIES)
        with self.assertRaises(Invalid):
            release.validate_selection(PINS['sdk'], stable, dict(REHEARSAL, versions=SERIES))
        with self.assertRaises(Invalid):
            release.validate_selection(PINS['sdk'], dict(stable, promotion=True), REHEARSAL)

    def test_archive_and_bundle_bytes_must_match(self):
        ui = self.work / 'ui'
        for client in ('react', 'vue'):
            folder = ui / 'dist' / client
            folder.mkdir(parents=True)
            (folder / 'flint-manifest.json').write_text('{}')
            (folder / 'app.js').write_text('verified')
        release.build_assets_module(ui / 'dist', self.work / 'initial')
        artifacts = {'flint-assets/sha256': release.assets_digest(self.work / 'initial')}
        (ui / 'sdk').mkdir()
        for package, key in release.ARCHIVES.items():
            archive = self.work / key
            metadata = json.dumps(dict(name=package, version=SDK,
                                       publishConfig=dict(access='public'))).encode()
            with tarfile.open(archive, 'w:gz') as target:
                entry = tarfile.TarInfo('package/package.json')
                entry.size = len(metadata)
                target.addfile(entry, io.BytesIO(metadata))
            artifacts[str(archive.relative_to(self.work))] = hashlib.sha256(archive.read_bytes()).hexdigest()
        with patch.object(release, 'ROOT', self.work):
            report = dict(REPORT, artifacts=artifacts)
            staged, packages = release.stage(self.work, report, SDK)
            self.assertEqual(len(packages), 4)
            (ui / 'dist/vue/app.js').write_text('changed')
            self.assertEqual((staged / 'vue/dist/app.js').read_text(), 'verified')
            self.assertRaisesRegex(Invalid, 'contents', release.stage, self.work, report, SDK)
            (ui / 'dist/vue/app.js').write_text('verified')
            archive.write_bytes(b'changed')
            self.assertRaisesRegex(Invalid, 'archive', release.stage, self.work, report, SDK)

    def test_keychain_token_is_only_in_npm_environment(self):
        token = 'fake-secret-in-memory'
        with patch.object(release.subprocess, 'run', side_effect=[
                subprocess.CompletedProcess([], 0, token + '\n', ''),
                subprocess.CompletedProcess([], 1, token, token)]) as process, \
                patch.dict(os.environ, NPM_CONFIG_REGISTRY='bad-origin', NODE_OPTIONS='unsafe'):
            with self.assertRaises(Invalid) as failed:
                release.npm(self.work, 'publish', 'candidate.tgz')
        self.assertNotIn(token, str(failed.exception))
        security, npm = process.call_args_list
        self.assertEqual(security.args[0][:2], ('/usr/bin/security', 'find-generic-password'))
        self.assertNotIn(token, str(npm.args))
        for option in ('--ignore-scripts', '--loglevel=silent', '--logs-max=0', '--registry=' + release.REGISTRY):
            self.assertIn(option, npm.args[0])
        env = npm.kwargs['env']
        self.assertEqual(env['FLINT_PUBLISH_TOKEN'], token)
        self.assertNotIn('NPM_CONFIG_REGISTRY', env)
        self.assertNotIn('NODE_OPTIONS', env)
        config = Path(env['NPM_CONFIG_USERCONFIG']).read_text()
        self.assertNotIn(token, config)
        self.assertIn('//registry.npmjs.org/:_authToken=${FLINT_PUBLISH_TOKEN}', config)

    def test_registry_missing_matching_and_conflicting_versions(self):
        name = '@assurrussa/flint-vue'
        args = name, SDK, 'sha512-ok', 'next'
        with patch.object(release, 'urlopen', side_effect=HTTPError('u', 404, '', {}, None)):
            self.assertFalse(release.package_exists(*args))
        with patch.object(release, 'urlopen', side_effect=HTTPError('u', 403, '', {}, None)):
            self.assertRaises(HTTPError, release.package_exists, *args)
        data = {'name': name, 'versions': {SDK: {'dist': {'integrity': 'sha512-ok'}}}, 'dist-tags': {'next': SDK}}
        with patch.object(release, 'urlopen', side_effect=lambda *_a, **_k: io.StringIO(json.dumps(data))):
            self.assertTrue(release.package_exists(*args))
            self.assertRaises(Invalid, release.package_exists, name, SDK, 'sha512-other', 'next')
            self.assertRaises(Invalid, release.package_exists, name, SDK, 'sha512-ok', 'latest')
            data['dist-tags']['next'] = PINS['sdk'] + '-rc.10'
            self.assertTrue(release.package_exists(*args))
            data['versions'].clear()
            self.assertRaisesRegex(Invalid, 'downgrade', release.package_exists, *args)
            data['dist-tags']['next'] = PINS['sdk'] + '-rc.2'
            self.assertFalse(release.package_exists(*args))
            data['dist-tags']['latest'] = '3.0.0'
            with self.assertRaisesRegex(Invalid, 'downgrade'):
                release.package_exists(name, '2.99.0', 'hash', 'latest')
            data['dist-tags']['next'] = 'garbage'
            self.assertRaises(Invalid, release.package_exists, *args)

    @patch('local_release.git')
    def test_dry_push_limits_exact_refs_without_writing(self, git):
        release.push(self.work, release.ASSETS, {release.MAIN: HEAD}, dry_run=True)
        git.assert_called_once_with(self.work, 'push', '--atomic', '--dry-run', release.ASSETS,
                                    HEAD + ':refs/heads/main')

    @patch('local_release.git')
    @patch('local_release.refs')
    def test_first_assets_release_and_retries(self, refs, git):
        ref = 'refs/tags/' + VERSIONS[CORE]
        args = self.work, self.work, HEAD, VERSIONS[CORE]
        refs.return_value = {}
        git.side_effect = ['', '', 'tree', 'date', 'commit']
        self.assertEqual(release.prepare_assets(*args), {release.MAIN: 'commit', ref: 'commit'})
        self.assertNotIn('-p', git.call_args.args)
        refs.return_value = {ref: 'commit', release.MAIN: 'later', 'refs/tags/v2.0.0': 'later'}
        git.side_effect = ['', '', 'tree', '', 'tree', f'Release {VERSIONS[CORE]} from {HEAD}']
        self.assertEqual(release.prepare_assets(*args), {})
        git.side_effect = ['', '', 'tree', '', 'changed']
        self.assertRaises(Invalid, release.prepare_assets, *args)
        self.assertRaises(Invalid, release.missing, {ref: 'other'}, {ref: 'commit'})

    def test_resume_refuses_newer_or_divergent_remote(self):
        expected = {CORE: HEAD, **COMMITS}
        existing = {'refs/tags/' + VERSIONS[CORE]: HEAD}
        self.assertEqual(len(release.pending_modules(existing, expected, VERSIONS)), 8)
        for version in (SERIES[CORE], SERIES[CORE] + '-rc.4'):
            other = {**existing, 'refs/tags/' + version: HEAD}
            self.assertRaises(ValueError, release.pending_modules, other, expected, VERSIONS)
        self.assertRaises(Invalid, release.pending_modules, dict.fromkeys(existing, 'different'), expected, VERSIONS)

    def test_complete_go_tags_do_not_authorize_resuming_an_older_candidate(self):
        expected = {CORE: HEAD, **COMMITS}
        existing = {'refs/tags/' + tag(m, version): expected[m] for m, version in VERSIONS.items()}
        self.assertEqual(release.pending_modules(existing, expected, VERSIONS), {})
        for module in (CORE, MEDIA):
            future = 'refs/tags/' + tag(module, 'v2.0.0')
            with self.subTest(future=future), self.assertRaisesRegex(Invalid, 'newer'):
                release.pending_modules({**existing, future: 'newer'}, expected, VERSIONS)
            for suffix in ('-rc.10', ''):
                newer = 'refs/tags/' + tag(module, SERIES[module] + suffix)
                with self.subTest(newer=newer), self.assertRaises(ValueError):
                    release.pending_modules({**existing, newer: 'newer'}, expected, VERSIONS)

    @patch('local_release.git', return_value='tree')
    @patch('local_release.refs')
    def test_missing_assets_tag_cannot_roll_main_back(self, refs, git):
        for version, newer in ((VERSIONS[CORE], SERIES[CORE] + '-rc.10'),
                               (VERSIONS[CORE], SERIES[CORE]),
                               (SERIES[CORE], 'v2.0.0-rc.1')):
            refs.return_value = {release.MAIN: 'newer', 'refs/tags/' + newer: 'newer'}
            with self.subTest(version=version, newer=newer), self.assertRaisesRegex(Invalid, 'newer'):
                release.prepare_assets(self.work, self.work, HEAD, version)
        self.assertFalse(any(c.args[1] == 'commit-tree' for c in git.call_args_list))

    @patch('local_release.git')
    @patch('local_release.refs')
    def test_assets_advance_to_newer_rc_and_stable(self, refs, git):
        tree = assets_tree(self.work)
        for version, stamp in ((SERIES[CORE] + '-rc.10', f'Release {VERSIONS[CORE]}'),
                               (SERIES[CORE], f'Release {VERSIONS[CORE]} from {HEAD}')):
            refs.return_value = {release.MAIN: 'previous', 'refs/tags/' + VERSIONS[CORE]: 'previous',
                                 'refs/heads/v2.0.0': 'branch', 'refs/tags/other/v2.0.0': 'other'}
            git.side_effect = ['', '', 'tree', '', 'previous', stamp,
                               tree, 'date', 'commit']
            with self.subTest(version=version):
                updates = release.prepare_assets(self.work, self.work, HEAD, version)
                self.assertEqual(updates, {release.MAIN: 'commit', 'refs/tags/' + version: 'commit'})
                self.assertEqual(git.call_args.args[3:5], ('-p', 'previous'))

    @patch('local_release.git')
    @patch('local_release.refs')
    def test_assets_preflight_rejects_unmanaged_main(self, refs, git):
        previous = 'refs/tags/' + VERSIONS[CORE]
        stamp = f'Release {VERSIONS[CORE]} from {HEAD}'
        tree = assets_tree(self.work)
        for parent, fetched, message, listing in (
                ('untagged', 'untagged', stamp, tree),
                ('old', 'changed', stamp, tree),
                ('old', 'old', 'Manual edits', tree),
                ('old', 'old', stamp, tree.replace('react/dist/app.js', 'react/dist/misc.js')),
                ('old', 'old', stamp, tree.replace('vue/dist/style.css', 'vue/dist/misc.css')),
                ('old', 'old', stamp, f'100644 blob {HEAD}\tREADME.md\0'),
                ('old', 'old', stamp, tree + f'100644 blob {HEAD}\t.github/workflows/ci.yml\0'),
                ('old', 'old', stamp, tree + f'100644 blob {HEAD}\treact/custom.go\0'),
                ('old', 'old', stamp, tree + f'120000 blob {HEAD}\tvue/dist/link\0'),
                ('old', 'old', stamp, tree + f'160000 commit {HEAD}\treact/dist/module\0')):
            refs.return_value = {release.MAIN: parent, previous: 'old'}
            git.side_effect = ['', '', 'tree', '', fetched, message, listing]
            with self.subTest(parent=parent, fetched=fetched, message=message, tail=listing[-35:]):
                self.assertRaises(Invalid, release.prepare_assets, self.work, self.work, HEAD, SERIES[CORE])
        self.assertFalse(any(c.args[1] in ('commit-tree', 'push') for c in git.call_args_list))

    @patch('local_release.git')
    def test_promotion_requires_verified_remote_rc_set_even_on_retry(self, git):
        expected = {CORE: HEAD, **COMMITS}
        versions = {**VERSIONS, MEDIA: SERIES[MEDIA] + '-rc.7'}
        commits = {m: f'{n:040x}' for n, m in enumerate(MODULES, 1)}
        rc = dict(mode='published', passed=True, tag=versions[CORE], commit=commits[CORE],
                  versions=dict(modules=versions), adapterCommits={m: commits[m] for m in ADAPTERS})
        stable = {'refs/tags/' + tag(m, v): expected[m] for m, v in SERIES.items()}
        remote = {'refs/tags/' + tag(m, v): commits[m] for m, v in versions.items()}
        annotated = 'c' * 40
        remote['refs/tags/' + tag(MEDIA, versions[MEDIA])] = annotated
        local = {**remote, **{oid + '^{commit}': oid for oid in commits.values()},
                 annotated + '^{commit}': commits[MEDIA]}
        git.side_effect = lambda root, command, ref: local[ref]
        for done in ({}, stable):
            existing = {**remote, **done}
            self.assertEqual(release.pending_modules(existing, expected, SERIES, rc=rc), {} if done else stable)
            for module, version in versions.items():
                ref = 'refs/tags/' + tag(module, version)
                newer = 'refs/tags/' + tag(module, SERIES[module] + '-rc.10')
                missing = existing.copy()
                missing.pop(ref)
                for bad in (missing, {**existing, ref: HEAD}, {**existing, newer: HEAD}):
                    with self.subTest(module=module, retry=bool(done)), self.assertRaises(Invalid):
                        release.pending_modules(bad, expected, SERIES, rc=rc)
        for invalid in (None, dict(rc, adapterCommits={}), dict(rc, adapterCommits=COMMITS),
                        dict(rc, versions=dict(modules=SERIES)), dict(rc, commit=HEAD)):
            with self.assertRaises(Invalid):
                release.pending_modules(remote, expected, SERIES, rc=invalid)

    @patch('local_release.sys.platform', 'darwin')
    @patch.dict(os.environ, CI='')
    @patch('local_release.prepare_source', return_value=(Path('repo'), {CORE: HEAD, **COMMITS}))
    @patch('local_release.verify_patches')
    @patch('local_release.stage', return_value=(Path('assets'), {}))
    @patch('local_release.refs')
    @patch('local_release.git')
    @patch('local_release.prepare_assets', return_value={})
    @patch('local_release.publish_modules')
    @patch('local_release.push')
    @patch('verify_release.verify_bundle')
    def test_promotion_preflight_uses_verified_rc_before_any_push(self, verify, push, modules, assets, git, refs, *_):
        report = dict(REPORT, versions=dict(sdk=PINS['sdk']), rehearsalVersions=SERIES,
                      promotion=True, baseTag=VERSIONS[CORE], base=HEAD)
        rc = dict(mode='published', passed=True, tag=VERSIONS[CORE], commit=HEAD,
                  versions=dict(modules=VERSIONS), adapterCommits=COMMITS)
        verify.return_value = report, rc
        (self.work / 'rehearsal.json').write_text(json.dumps(dict(REHEARSAL, versions=SERIES, patches={})))
        commits = {CORE: HEAD, **COMMITS}
        remote = {'refs/tags/' + tag(m, v): commits[m] for m, v in VERSIONS.items()}
        refs.return_value = remote.copy()
        refs.return_value.pop('refs/tags/' + tag(LOCKS, VERSIONS[LOCKS]))
        git.side_effect = lambda root, command, ref: remote.get(ref, ref.removesuffix('^{commit}'))
        args = ['local_release.py', '--publish', '--version', PINS['sdk'], '--report', str(self.work / 'report.json')]
        with patch('sys.argv', args):
            with self.assertRaisesRegex(Invalid, 'locks'):
                release.main()
            assets.assert_not_called()
            modules.assert_not_called()
            push.assert_not_called()
            refs.return_value = remote
            release.main()
            modules.assert_called_once()

    @patch('local_release.git')
    @patch('local_release.prepare_candidate')
    def test_recreated_commits_and_patches_must_match(self, candidate, git):
        candidate.return_value = self.work, dict.fromkeys(PATCHES, 'diff')
        hashes = dict.fromkeys(PATCHES, hashlib.sha256(b'diff').hexdigest())
        rehearsal = dict(REHEARSAL, patches=hashes)
        git.side_effect = [HEAD, *COMMITS.values()]
        _, expected = release.prepare_source(self.work, HEAD, rehearsal, {})
        self.assertEqual(expected, {CORE: HEAD, **COMMITS})
        git.side_effect = ['other']
        self.assertRaises(Invalid, release.prepare_source, self.work, HEAD, rehearsal, {})
        hashes[PATCHES[2]] = 'changed'
        self.assertRaises(Invalid, release.prepare_source, self.work, HEAD, rehearsal, {})

    @patch('local_release.run')
    @patch('local_release.push')
    def test_public_checksums_guard_each_dependency_stage(self, push, run):
        expected = {CORE: HEAD, **COMMITS}
        updates = {'refs/tags/' + tag(m, v): expected[m] for m, v in VERSIONS.items() if m != CORE}
        args = self.work, {}, self.work, REHEARSAL, expected, updates
        run.return_value = json.dumps(dict(Origin=dict(Hash=HEAD), Version=VERSIONS[CORE], Sum='bad', GoModSum='mod'))
        self.assertRaises(Invalid, release.publish_modules, *args)
        self.assertEqual(push.call_count, 1)
        push.reset_mock()
        run.side_effect = [json.dumps(dict(Origin=dict(Hash=expected[m]), Version=VERSIONS[m], **REHEARSAL['sums'][m]))
                           for group in release.GROUPS for m in group]
        release.publish_modules(*args)
        groups = [list(call.args[-1]) for call in push.call_args_list]
        self.assertEqual(groups[0], ['refs/tags/' + tag(LOCKS, VERSIONS[LOCKS])])
        self.assertEqual(len(groups[1]), 6)
        self.assertEqual(groups[2], ['refs/tags/' + tag(MEDIA, VERSIONS[MEDIA])])

    @patch('local_release.sys.platform', 'darwin')
    @patch.dict(os.environ, CI='')
    @patch('local_release.prepare_source', return_value=(Path('repo'), {CORE: HEAD, **COMMITS}))
    @patch('local_release.refs', return_value={})
    @patch('local_release.prepare_assets', return_value={})
    @patch('local_release.publish_modules')
    @patch('local_release.push')
    @patch('local_release.package_exists', side_effect=[True, False, False, True])
    @patch('local_release.npm')
    def test_resume_only_missing_npm_packages(self, npm, exists, push, modules, *_):
        packages = {'first': (Path('first.tgz'), 'hash1'), 'second': (Path('second.tgz'), 'hash2')}
        release.publish(self.work, REPORT, REHEARSAL, SDK, self.work, packages)
        self.assertEqual(npm.call_count, 2)
        self.assertEqual(npm.call_args.args[1:], ('publish', 'second.tgz', '--access=public', '--tag=next'))
        self.assertEqual(exists.call_count, 4)
        modules.assert_called_once()
        self.assertEqual([(call.args[1], call.kwargs.get('dry_run', False)) for call in push.call_args_list],
                         [(release.SOURCE, True), (release.ASSETS, True), (release.ASSETS, False)])

    @patch('local_release.sys.platform', 'darwin')
    @patch.dict(os.environ, CI='')
    @patch('local_release.prepare_source', return_value=(Path('repo'), {CORE: HEAD, **COMMITS}))
    @patch('local_release.refs', return_value={})
    @patch('local_release.prepare_assets', return_value={release.MAIN: HEAD})
    @patch('local_release.publish_modules')
    @patch('local_release.push', side_effect=[None, Invalid('no permission')])
    def test_assets_preflight_failure_stops_before_go_upload(self, push, modules, *_):
        with self.assertRaisesRegex(Invalid, 'permission'):
            release.publish(self.work, REPORT, REHEARSAL, SDK, self.work, {})
        self.assertTrue(all(call.kwargs['dry_run'] for call in push.call_args_list))
        modules.assert_not_called()


if __name__ == '__main__':
    unittest.main()
