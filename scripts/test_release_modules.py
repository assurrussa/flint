"""Offline tests of release pins and the adapter-only metadata exception."""
import base64
import copy
import hashlib
import os
from pathlib import Path
import subprocess
import tempfile
import unittest
from unittest.mock import patch

from release_policy import SERIES, shared_dependencies
from release_candidate import PATCHES, documented_versions, next_candidate, release_versions, select_candidate, tag, verify_published_refs
from release_evidence import Invalid, integration_set, integrations, verify_patches
from release_modules import ADAPTERS, ANALYTICS, CORE, DEPENDENCIES, MEDIA, MCP, MODULES, UPLOADS, pin_dependencies, verify_adapter

CANDIDATE = next_candidate([])


def pin(path):
    def checksum(label):
        digest = hashlib.sha256((path + label).encode()).digest()
        return 'h1:' + base64.b64encode(digest).decode()

    version = CANDIDATE.get(path, 'v0.2.0')
    return dict(Path=path, Version=version, Sum=checksum('zip'), GoModSum=checksum('mod'))


class EvidenceTests(unittest.TestCase):
    def test_never_propose_an_rc_for_a_released_series(self):
        for module, version in SERIES.items():
            with self.subTest(module=module), self.assertRaisesRegex(ValueError, 'already stable'):
                next_candidate([tag(module, version), tag(module, version + '-rc.3')])
        self.assertEqual(next_candidate(['v0.9.9', tag(MCP, 'v0.0.9')]), CANDIDATE)

    def test_existing_rc_numbers(self):
        tags = [SERIES[CORE] + '-rc.9', tag(MCP, SERIES[MCP] + '-rc.10'), 'v1.708.0-rc.99', SERIES[CORE] + '-rc.12-extra']
        versions = next_candidate(tags)
        self.assertEqual(versions[CORE], SERIES[CORE] + '-rc.11')
        for path in ADAPTERS:
            self.assertEqual(versions[path], SERIES[path] + '-rc.11')

    def test_select_candidate_validation(self):
        tags = [SERIES[CORE] + '-rc.1', tag(MCP, SERIES[MCP] + '-rc.1')]
        self.assertEqual(select_candidate(tags), next_candidate(tags))
        self.assertEqual(select_candidate(tags, ''), next_candidate(tags))
        expected = {path: SERIES[path] + '-rc.3' for path in MODULES}
        for spec in ('3', 'rc.3', SERIES[CORE] + '-rc.3'):
            self.assertEqual(select_candidate(tags, spec), expected)
        for bad in ('0', '-1', 'rc.0', SERIES[CORE] + '-rc.0', SERIES[CORE] + '-rc.3-alpha',
                    'v2.0.0-rc.3', '3\n', '   ', 3):
            with self.subTest(bad=bad):
                self.assertRaises(ValueError, select_candidate, tags, bad)
        for stale in ('1', 'rc.1', SERIES[CORE] + '-rc.1'):
            with self.subTest(stale=stale):
                self.assertRaisesRegex(ValueError, 'greater than existing rc.1', select_candidate, tags, stale)
        self.assertRaisesRegex(ValueError, 'greater than existing rc.2',
                               select_candidate, [tag(MCP, SERIES[MCP] + '-rc.2')], '2')
        self.assertRaisesRegex(ValueError, 'already stable',
                               select_candidate, [tag(MCP, SERIES[MCP])], '3')

    @patch('release_candidate.subprocess.check_output')
    def test_public_tags_match_commits(self, remote):
        commits = {path: str(index) * 40 for index, path in enumerate(MODULES, 1)}
        refs = {path: 'refs/tags/' + tag(path, version) for path, version in CANDIDATE.items()}
        lines = [commits[path] + '\t' + ref for path, ref in refs.items()]
        lines[0] += '^{}'
        lines.append('e' * 40 + '\t' + refs[CORE])
        remote.return_value = '\n'.join(lines)
        work = Path('isolated/work')
        verify_published_refs(work, {}, CANDIDATE, commits)
        self.assertEqual(remote.call_args.kwargs['cwd'], work)
        self.assertEqual(remote.call_args.kwargs['env']['GIT_CEILING_DIRECTORIES'], str(work.parent))
        for bad in (lines[:-1], lines[1:], lines + [lines[1]], [lines[0].replace('1' * 40, '9' * 40), *lines[1:]]):
            remote.return_value = '\n'.join(bad)
            self.assertRaises(SystemExit, verify_published_refs, work, {}, CANDIDATE, commits)

    def test_patch_integrity(self):
        with tempfile.TemporaryDirectory() as work:
            directory = Path(work) / 'candidate'
            directory.mkdir()
            hashes = {}
            for name in PATCHES:
                (directory / name).write_bytes(name.encode())
                hashes[name] = hashlib.sha256(name.encode()).hexdigest()
            self.assertEqual(verify_patches(Path(work), hashes), hashes)
            self.assertRaises(Invalid, verify_patches, Path(work), {})
            path = directory / PATCHES[0]
            path.write_bytes(b'changed')
            self.assertRaises(Invalid, verify_patches, Path(work), hashes)
            path.unlink()
            self.assertRaises(Invalid, verify_patches, Path(work), hashes)
            path.symlink_to(directory / PATCHES[1])
            hashes[PATCHES[0]] = hashes[PATCHES[1]]
            self.assertRaises(Invalid, verify_patches, Path(work), hashes)

    def test_release_channels(self):
        env = {key: CANDIDATE[path] for path, key in MODULES.items()}
        self.assertEqual(release_versions(env), CANDIDATE)
        self.assertEqual(tag(CORE, CANDIDATE[CORE]), SERIES[CORE] + '-rc.1')
        self.assertEqual(tag(MCP, CANDIDATE[MCP]), 'integrations/mcp/' + SERIES[MCP] + '-rc.1')
        for bad in ('v0.1.0', 'latest', 'v0.1.0-rc.1\n', ''):
            with self.assertRaises(SystemExit):
                release_versions(dict(env, FLINT_MCP_VERSION=bad))

    def test_documented_adapter_versions(self):
        def commands(pins):
            return ''.join(f'go get {path}@{pins[path]}\n' for path in ADAPTERS)

        revision = 'v0.0.0-20261221001332-71965b9f62cf'
        local = dict.fromkeys(MODULES, revision)
        for pins in (local, CANDIDATE, SERIES, {**CANDIDATE, MCP: SERIES[MCP] + '-rc.3'}):
            self.assertEqual(documented_versions(pins[CORE], commands(pins)), pins)
        guide = commands(CANDIDATE)
        self.assertEqual(documented_versions(CANDIDATE[CORE], guide.replace('go get ', '  go get ')), CANDIDATE)
        for version, text in (
                (revision, commands({**local, MCP: revision[:-1] + '0'})),
                (CANDIDATE[CORE], commands({**CANDIDATE, MCP: CANDIDATE[CORE]})),
                (CANDIDATE[CORE], commands({**CANDIDATE, MCP: SERIES[MCP]})),
                (CANDIDATE[CORE], commands({**CANDIDATE, ANALYTICS: 'latest'})),
                (CANDIDATE[CORE], guide + guide.splitlines()[0]),
                (CANDIDATE[CORE], guide + f'go get {ANALYTICS}'),
                (CANDIDATE[CORE], guide + f'  go get {ANALYTICS}@latest'),
                (revision, commands(local) + f'go get {MCP}@latest # extra command'),
                (CANDIDATE[CORE], guide.split('\n', 1)[1]),
                (CANDIDATE[CORE], guide.replace(ANALYTICS, MCP))):
            with self.subTest(version=version, guide=text), self.assertRaises(SystemExit):
                documented_versions(version, text)

    def test_rc_evidence(self):
        commit = 'a' * 40
        versions = dict(CANDIDATE)
        info = dict(mode='local', commit=commit, rehearsalVersions=versions)
        data = dict(info, status='pass', rehearsal=True, versions=versions,
                    adapterCommits={path: 'b' * 40 for path in ADAPTERS},
                    sums={path: {key: pin(path)[key] for key in ('Sum', 'GoModSum')} for path in MODULES},
                    consumers={'core': {CORE: versions[CORE]}, 'joint': versions, 'starter': versions},
                    checks=[dict(criteria=['B2.1'], status='unverified', published=False, reason='Local fixture'),
                            dict(criteria=['B2.2'], status='pass'),
                            dict(criteria=['B2.3'], status='pass', processor='loopback'),
                            dict(criteria=['B2.4'], status='pass', issuer='loopback')])
        for path in ADAPTERS:
            keys = [path, *sorted(DEPENDENCIES[path])]
            data['consumers'][path.split('/')[-1]] = {key: versions[key] for key in keys}
        data['dependencies'] = {name: shared_dependencies(selected) for name, selected in data['consumers'].items()}
        baseline = copy.deepcopy(data)
        baseline.update(rehearsal=False, adapterCommits=dict.fromkeys(data['adapterCommits'], commit))
        self.assertRaises(Invalid, integrations, baseline, info)
        baseline['candidate'] = data
        self.assertEqual(integrations(baseline, info)['candidate']['installationStatus'], 'unverified')
        for mutate in (lambda d: d['checks'][0].update(status='pass', published=True),
                       lambda d: d['checks'][2].update(processor='other'),
                       lambda d: d['checks'][3].update(status='skipped'),
                       lambda d: d['consumers']['mediaresizer'].update({UPLOADS: 'v0.1.0'}),
                       lambda d: d['sums'].pop(MCP),
                       lambda d: d['dependencies']['starter'].pop('google.golang.org/api'),
                       lambda d: d['dependencies']['core'].update({'golang.org/x/oauth2': 'v0.0.1'}),
                       lambda d: d['adapterCommits'].pop(UPLOADS)):
            wrong = copy.deepcopy(data)
            mutate(wrong)
            self.assertRaises(Invalid, integration_set, wrong, info, True)
        data.update(mode='published', rehearsal=False)
        data['checks'][0] = dict(criteria=['B2.1'], status='pass', published=True)
        info.update(mode='published', tag=versions[CORE], adapterCommits=dict(data['adapterCommits']),
                    requestedAdapters={k: versions[m] for m, k in MODULES.items() if m != CORE})
        self.assertTrue(integrations(data, info)['published'])
        data['adapterCommits'][MCP] = 'c' * 40
        self.assertRaises(Invalid, integrations, data, info)


class ModuleTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    def fixture(self, module, deps):
        folder = self.root / module.removeprefix(CORE + '/')
        folder.mkdir(parents=True)
        lines = ''.join(f'\t{path} v0.0.0\n' for path in deps)
        manifest = (f'module {module}\n\ngo 1.27.5\n\nrequire (\n{lines}\texample.org/native v0.2.0\n)\n'
                    f'\nreplace {CORE} => ../..\n')
        (folder / 'go.mod').write_text(manifest)
        (folder / 'go.sum').write_text('example.org/native v0.2.0 ' + pin('native')['Sum'] + '\n')
        return folder

    def test_all_consumers(self):
        cases = [(module, sorted(deps)) for module, deps in DEPENDENCIES.items() if deps]
        for module, deps in cases:
            with self.subTest(module=module):
                folder = self.fixture(module, deps)
                pins = {path: pin(path) for path in deps}
                mod, sums = folder / 'go.mod', folder / 'go.sum'
                original = sums.read_bytes()
                expected = mod.read_text()
                for path in deps:
                    expected = expected.replace(f'{path} v0.0.0', f"{path} {pins[path]['Version']}")
                pin_dependencies(folder, pins)
                self.assertEqual(mod.read_text(), expected)
                self.assertTrue(sums.read_bytes().startswith(original))
                before = sums.read_bytes()
                pin_dependencies(folder, pins)
                self.assertEqual(sums.read_bytes(), before)
                for path, item in pins.items():
                    self.assertIn(f"{path} {item['Version']} {item['Sum']}\n", sums.read_text())
                    self.assertIn(f"{path} {item['Version']}/go.mod {item['GoModSum']}\n", sums.read_text())

    def test_bad_pins_leave_both_files_alone(self):
        folder = self.fixture(UPLOADS, [CORE])
        before = [(path, path.read_bytes()) for path in folder.iterdir()]
        for pins in ({}, {CORE: pin(MCP)}, {CORE: pin(CORE), MCP: pin(MCP)},
                     {CORE: dict(pin(CORE), Version='main')}, {CORE: dict(pin(CORE), GoModSum='')}):
            with self.assertRaises(SystemExit):
                pin_dependencies(folder, pins)
            for path, content in before:
                self.assertEqual(path.read_bytes(), content)

    def git(self, *args):
        return subprocess.check_output(['git', *args], cwd=self.root, env=self.env, text=True).strip()

    def snapshot(self, parent=None):
        self.git('add', 'integrations', 'LICENSE', '.gitattributes')
        args = ('-p', parent) if parent else ()
        return self.git('commit-tree', self.git('write-tree'), *args, '-m', 'fixture')

    def test_adapter_lineage_and_changes(self):
        self.env = {k: v for k, v in os.environ.items() if not k.startswith('GIT_')}
        self.env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1',
                        GIT_AUTHOR_NAME='Test', GIT_AUTHOR_EMAIL='test@example.test',
                        GIT_COMMITTER_NAME='Test', GIT_COMMITTER_EMAIL='test@example.test')
        self.git('init', '-q')
        folder = self.fixture(MEDIA, [CORE, UPLOADS])
        source = folder / 'adapter.go'
        source.write_text('package mediaresizer\n')
        license_file = self.root / 'LICENSE'
        license_file.write_text('Terms\n')
        attributes = [path / '.gitattributes' for path in (self.root, folder.parent)]
        for path in attributes:
            path.write_text('*.go text\n')
        base = self.snapshot()

        def verify(ref):
            verify_adapter(self.root, self.env, base, MEDIA, ref)

        verify(base)
        pin_dependencies(folder, {CORE: pin(CORE), UPLOADS: pin(UPLOADS)})
        tagged = self.snapshot(base)
        verify(tagged)
        with self.assertRaises(SystemExit):
            verify(self.snapshot())  # Same metadata, but no common parent.
        mod, sums = folder / 'go.mod', folder / 'go.sum'
        for path, old, new in (
            (source, 'package', '// changed\npackage'),
            (license_file, 'Terms', 'Other terms'),
            (attributes[0], 'text', 'export-ignore'),
            (attributes[1], 'text', 'export-ignore'),
            (mod, 'go 1.27.5', 'go 1.27.6'),
            (mod, 'v0.2.0', 'v0.2.1'),
            (mod, '../..', '../other'),
            (sums, 'v0.2.0', 'v0.2.1'),
            (sums, '/go.mod', '/wrong'),
        ):
            original = path.read_text()
            path.write_text(original.replace(old, new))
            with self.subTest(path=path.name, field=old), self.assertRaises(SystemExit):
                verify(self.snapshot(base))
            path.write_text(original)
        self.git('add', 'integrations')
        self.git('update-index', '--chmod=+x', 'integrations/mediaresizer/go.mod')
        with self.assertRaises(SystemExit):
            verify(self.git('commit-tree', self.git('write-tree'), '-p', base, '-m', 'mode'))


if __name__ == '__main__':
    unittest.main()
