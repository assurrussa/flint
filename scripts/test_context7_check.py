"""Contract tests for the public documentation probe. No live service is required."""
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import context7_check as check


def snippet(page, body):
    return f'### Example\n\nSource: https://github.com/assurrussa/flint/blob/main/{page}\n\n{body}'


QUESTION = {'from': ['docs/forms.md'], 'evidence': ['RenderForm']}


class Context7Checks(unittest.TestCase):
    def setUp(self):
        # Synthetic index activity must stay out of the live workflow log.
        output = patch('sys.stdout', new_callable=io.StringIO)
        output.start()
        self.addCleanup(output.stop)

    def test_questions_and_evidence_exist(self):
        cases = check.questions()
        self.assertEqual(len(cases), len({case['id'] for case in cases}))
        self.assertEqual(len(cases), len({case['title'] for case in cases}))
        self.assertEqual(len(cases), len({case.get('lookup', case['en']) for case in cases}))
        self.assertGreaterEqual(len(cases), 25)
        for case in cases:
            with self.subTest(case=case['id']):
                self.assertRegex(case['ru'], '[а-я]')
                self.assertRegex(case['en'], '[a-z]')
                self.assertTrue(case['title'].strip())
                self.assertIn(case.get('exampleLanguage', 'Go'), ('Go', 'TypeScript', None))
                if 'lookupLanguage' in case:
                    self.assertIn('lookup', case)
                    self.assertIn(case['lookupLanguage'], ('Go', 'TypeScript', None))
                if 'lookup' in case:
                    self.assertRegex(case['lookup'], '[a-z]')
                    self.assertNotEqual(case['lookup'], case['en'])
                self.assertTrue(case['from'] and case['evidence'])
                texts = [(check.ROOT / file).read_text() for file in case['from']]
                for term in case['evidence']:
                    self.assertTrue(term.strip() and any(check.has_evidence(text, term) for text in texts), term)

    def test_stale_installation_is_not_a_hit(self):
        install = next(q for q in check.questions() if q['id'] == 'install')
        command, = install['evidence']
        for wrong in ('go get github.com/assurrussa/flint@old', command + 'abc', command + '-rc.1',
                      command + '+incompatible', command + '.1'):
            self.assertIsNone(check.grade(install, snippet('docs/installation.md', wrong))['match'], wrong)
        for current in (command, f'Run `{command}`.', f'$ {command}\n', command + '.'):
            self.assertTrue(check.grade(install, snippet('docs/installation.md', current))['match'], current)

    def test_match_identifiers_without_breaking_calls_and_method_chains(self):
        for term, text in [('flint.Access', 'flint.AccessConfig'), ('RenderForm', 'RenderFormPreview'),
                           ('RenderForm', 'OtherRenderForm'), ('flint.Get', 'otherflint.Get'),
                           ('@assurrussa/flint-vue', '@assurrussa/flint-vue-legacy'),
                           ('flint:doctor', 'flint:doctor:verbose'), ('8.3.8', '8.3.80')]:
            self.assertFalse(check.has_evidence(text, term), text)
        for term, text in [('RenderForm', 'flint.RenderForm(w, r, form)'), ('.Menu(', 'page.Menu("posts")'),
                           ('Validate[', 'request.Validate[Post]'), ('dashboard.', 'dashboard.Widget'),
                           ('/restore', '"/posts/{id}/restore"'), ('8.3.8', 'Use Vite 8.3.8.')]:
            self.assertTrue(check.has_evidence(text, term), text)

    def test_generic_rules_and_misattributed_examples_do_not_count(self):
        text = 'LIBRARY RULES\nUse RenderForm\n' + snippet('docs/forms.md', 'Background only')
        text += '\n------------\n' + snippet('docs/other.md', 'Use RenderForm')
        self.assertIsNone(check.grade(QUESTION, text)['match'])
        self.assertTrue(check.grade(QUESTION, text)['sourceHit'])
        foreign = snippet('docs/forms.md', 'RenderForm').replace('assurrussa/', 'other/')
        self.assertFalse(check.grade(QUESTION, foreign)['sourceHit'])
        mixed = snippet('docs/forms.md', 'Background only') + '\n' + foreign
        self.assertIsNone(check.grade(QUESTION, mixed)['match'])
        result = check.grade(QUESTION, text + '\n------------\n' + snippet('docs/forms.md', 'flint.RenderForm()'))
        self.assertEqual(result['match'], {'source': 'docs/forms.md', 'rank': 3, 'term': 'RenderForm'})

    @patch.dict(os.environ, {'CONTEXT7_API_KEY': 'test-only'})
    @patch('context7_check.urllib.request.urlopen')
    def test_sse_and_plain_json_do_not_forward_authorization(self, opened):
        body = b'{"result":{"content":[{"type":"text","text":"Documentation"}]}}'
        for data in (body, b'event: message\ndata: ' + body + b'\n\n'):
            opened.return_value = io.BytesIO(data)
            self.assertEqual(check.mcp('query-docs', libraryId=check.LIBRARY, query='Test'), 'Documentation')
            req = opened.call_args.args[0]
            self.assertEqual(req.unredirected_hdrs['Authorization'], 'Bearer test-only')
            self.assertNotIn('Authorization', req.headers)
            self.assertNotIn(b'test-only', req.data)
            self.assertNotIn('test-only', req.full_url)

    @patch('context7_check.request')
    def test_quota_is_not_a_zero_result(self, service):
        service.return_value = {'result': {'isError': True, 'content': [{'text': 'Monthly quota exceeded.'}]}}
        with self.assertRaisesRegex(SystemExit, 'quota exhausted'):
            check.mcp('query-docs')

    @patch('context7_check.request')
    def test_only_an_explicit_no_match_for_this_library_counts_as_a_miss(self, service):
        empty = 'No documentation in "/assurrussa/flint" matched this query. Try a more specific query.'
        kwargs = dict(libraryId=check.LIBRARY, query='A question')
        service.return_value = {'result': {'isError': True, 'content': [{'text': empty}]}}
        self.assertEqual(check.grade(QUESTION, check.mcp('query-docs', **kwargs))['sources'], [])
        with self.assertRaisesRegex(SystemExit, 'resolve-library-id'):
            check.mcp('resolve-library-id')
        for error in ['Service unavailable', empty.replace('/assurrussa/flint', '/other/flint')]:
            service.return_value['result']['content'][0]['text'] = error
            with self.assertRaisesRegex(SystemExit, 'query-docs'):
                check.mcp('query-docs', **kwargs)
        service.return_value = {'error': {'message': empty}}
        with self.assertRaisesRegex(SystemExit, 'query-docs'):
            check.mcp('query-docs', **kwargs)

    @patch('context7_check.time.sleep')
    @patch('context7_check.metadata', return_value={'state': 'finalized'})
    @patch('context7_check.mcp')
    def test_guide_sends_one_english_lookup_per_topic_and_cannot_resume_as_full(self, tool, _metadata, _sleep):
        cases = check.questions()
        tool.side_effect = ['Context7-compatible library ID: /assurrussa/flint'] + [
            snippet(q['from'][0], q['evidence'][0]) for q in cases]
        with tempfile.TemporaryDirectory(prefix='flint.context7.') as tmp:
            report = Path(tmp) / 'guide.json'
            args = ['context7_check', '--report', str(report)]
            with patch('sys.argv', args + ['--guide']):
                check.main()
            data = json.loads(report.read_text())
            self.assertEqual(data['suite'], 'guide')
            self.assertEqual(len(data['results']), len(cases))
            self.assertEqual(tool.call_count, len(cases) + 1)
            for case, call in zip(cases, tool.call_args_list[1:]):
                self.assertEqual(call.kwargs['query'], case.get('lookup', case['en']))
                language = case.get('lookupLanguage', case.get('exampleLanguage', 'Go'))
                self.assertEqual(call.kwargs.get('language'), language)
            tool.reset_mock()
            with patch('sys.argv', args + ['--resume']), self.assertRaisesRegex(SystemExit, 'suite'):
                check.main()
            tool.assert_not_called()

    @patch('context7_check.request')
    def test_invalid_report_paths_and_old_scores_use_no_quota(self, service):
        with tempfile.TemporaryDirectory(prefix='flint.context7.') as tmp:
            report = Path(tmp) / 'report.json'
            args = ['context7_check', '--report', str(report)]
            with patch('sys.argv', args + ['--resume']), self.assertRaisesRegex(SystemExit, 'missing'):
                check.main()
            report.write_text(json.dumps({'questions': check.questions(), 'results': []}))
            with patch('sys.argv', args), self.assertRaisesRegex(SystemExit, 'new report'):
                check.main()
            with patch('sys.argv', args + ['--resume']), self.assertRaisesRegex(SystemExit, 'scoring'):
                check.main()
        service.assert_not_called()

    @patch.dict(os.environ, {'CONTEXT7_API_KEY': 'test-only'})
    @patch('context7_check.urllib.request.urlopen')
    def test_public_sample_checks_rules_and_current_source_without_authentication(self, opened):
        rules = json.loads((check.ROOT / 'context7.json').read_text())['rules']
        header = '\n'.join('- ' + rule for rule in rules) + '\n\n'
        command = check.questions()[0]['evidence'][0]
        current = snippet('docs/installation.md', command)
        opened.return_value = io.BytesIO((header + current).encode())
        with patch('sys.argv', ['context7_check', '--sample']):
            check.main()
        opened.assert_called_once()
        request = opened.call_args.args[0]
        self.assertEqual(request.full_url, 'https://context7.com/assurrussa/flint/llms.txt')
        self.assertEqual(request.get_method(), 'GET')
        self.assertFalse(request.has_header('Authorization'))
        for text, reason in [(current, 'rules'), (header + current + 'abc', 'revision'),
                             (header + snippet('docs/other.md', command), 'revision')]:
            opened.return_value = io.BytesIO(text.encode())
            with self.assertRaisesRegex(SystemExit, reason):
                check.public_sample()

    @patch('context7_check.time.sleep')
    @patch('context7_check.metadata', return_value={'state': 'finalized'})
    @patch('context7_check.mcp')
    def test_full_run_requires_both_the_threshold_and_current_installation(self, tool, _metadata, _sleep):
        cases = check.questions()
        resolved = 'Context7-compatible library ID: /assurrussa/flint'
        answers = [snippet(q['from'][0], q['evidence'][0]) for q in cases for _ in ('en', 'ru')]
        allowed_misses = len(answers) * 5 // 100
        self.assertEqual(cases[0]['id'], 'install')
        with tempfile.TemporaryDirectory(prefix='flint.context7.') as tmp:
            def run(name, replies):
                tool.side_effect = [resolved, *replies]
                args = ['context7_check', '--report', str(Path(tmp) / name)]
                with patch('sys.argv', args):
                    check.main()

            misses = ['No evidence'] * allowed_misses
            run('pass.json', answers[:len(answers) - allowed_misses] + misses)
            self.assertEqual([call.kwargs['query'] for call in tool.call_args_list[1:]],
                             [case[lang] for case in cases for lang in ('en', 'ru')])
            with self.assertRaisesRegex(SystemExit, 'Below'):
                run('below.json', answers[:len(answers) - allowed_misses - 1] + misses + ['No evidence'])
            with self.assertRaisesRegex(SystemExit, 'No installation'):
                run('stale.json', [answers[0] + '-rc.1'] * 2 + answers[2:])

    @patch.dict(os.environ, {'CONTEXT7_API_KEY': ''})
    @patch('context7_check.request')
    def test_never_refresh_anonymously(self, service):
        with self.assertRaisesRegex(SystemExit, 'write access'):
            check.refresh()
        service.assert_not_called()

    @patch.dict(os.environ, {'CONTEXT7_API_KEY': 'test-only'})
    @patch('context7_check.time.sleep')
    @patch('context7_check.metadata')
    @patch('context7_check.request')
    def test_refresh_waits_for_a_later_finalized_index(self, service, metadata, sleep):
        old = dict(state='finalized', totalSnippets=1, lastUpdateDate='2026-01-01T00:00:00Z')
        new = dict(old, lastUpdateDate='2026-01-02T00:00:00Z')
        metadata.side_effect = [old, old, dict(new, state='processing'), new]
        check.refresh()
        service.assert_called_once()
        endpoint, data = service.call_args.args
        self.assertEqual(endpoint, 'https://context7.com/api/v1/refresh')
        self.assertEqual(json.loads(data), {'libraryName': '/assurrussa/flint'})
        self.assertEqual(sleep.call_count, 3)

    @patch('context7_check.time.sleep')
    @patch('context7_check.metadata', return_value={'state': 'finalized', 'lastUpdateDate': '2026-01-01'})
    @patch('context7_check.mcp')
    def test_resume_never_mixes_indexes_or_repeats_completed_prompts(self, tool, metadata, _sleep):
        resolved = 'Context7-compatible library ID: /assurrussa/flint'
        with tempfile.TemporaryDirectory(prefix='flint.context7.') as tmp:
            report = Path(tmp) / 'report.json'
            args = ['context7_check', '--smoke', '--report', str(report), '--minimum', '0']
            command = check.questions()[0]['evidence'][0]
            tool.side_effect = [resolved, snippet('docs/installation.md', command), SystemExit('quota')]
            with patch('sys.argv', args), self.assertRaisesRegex(SystemExit, 'quota'):
                check.main()
            self.assertEqual(len(json.loads(report.read_text())['results']), 1)

            tool.reset_mock()
            tool.side_effect = [resolved] + [snippet('docs/forms.md', 'RenderForm')] * 7
            with patch('sys.argv', args + ['--resume']):
                check.main()
            self.assertEqual(tool.call_count, 8)  # one resolve, seven remaining prompts
            self.assertEqual(len(json.loads(report.read_text())['results']), 8)
            metadata.return_value = {'state': 'finalized', 'lastUpdateDate': '2026-02-01'}
            tool.side_effect = [resolved]
            with patch('sys.argv', args + ['--resume']), self.assertRaisesRegex(SystemExit, 'Index changed'):
                check.main()


if __name__ == '__main__':
    unittest.main()
