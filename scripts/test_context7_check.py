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
        self.assertGreaterEqual(len(cases), 25)
        for case in cases:
            with self.subTest(case=case['id']):
                self.assertRegex(case['ru'], '[а-я]')
                self.assertRegex(case['en'], '[a-z]')
                self.assertTrue(case['from'] and case['evidence'])
                texts = [(check.ROOT / file).read_text() for file in case['from']]
                for term in case['evidence']:
                    self.assertTrue(term.strip() and any(term in text for text in texts), term)

    def test_stale_installation_is_not_a_hit(self):
        install = next(q for q in check.questions() if q['id'] == 'install')
        stale = snippet('docs/installation.md', 'go get github.com/assurrussa/flint@old')
        self.assertIsNone(check.grade(install, stale)['match'])
        current = snippet('docs/installation.md', install['evidence'][0])
        self.assertTrue(check.grade(install, current)['match'])

    def test_generic_rules_and_misattributed_examples_do_not_count(self):
        text = 'LIBRARY RULES\nUse RenderForm\n' + snippet('docs/forms.md', 'Background only')
        text += '\n------------\n' + snippet('docs/other.md', 'Use RenderForm')
        self.assertIsNone(check.grade(QUESTION, text)['match'])
        self.assertTrue(check.grade(QUESTION, text)['sourceHit'])
        foreign = snippet('docs/forms.md', 'RenderForm').replace('assurrussa/', 'other/')
        self.assertFalse(check.grade(QUESTION, foreign)['sourceHit'])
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
            with patch('sys.argv', args + ['--resume']), self.assertRaisesRegex(SystemExit, 'Index or questions'):
                check.main()


if __name__ == '__main__':
    unittest.main()
