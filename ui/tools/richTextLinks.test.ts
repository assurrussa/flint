import assert from 'node:assert/strict'
import test from 'node:test'

import { parseRichTextBlocks, validateRichTextLinkHref } from '../src/shared/richTextFormatting.ts'

test('RichText link validator allows https, mailto, and local paths and rejects unsafe targets', () => {
  for (const href of ['https://example.com/docs', 'mailto:team@example.com', '/admin/posts/1#comments']) {
    assert.equal(validateRichTextLinkHref(href), href)
  }
  for (const bad of [
    '',
    ' https://example.com',
    'javascript:alert(1)',
    'data:text/html,hi',
    'vbscript:msgbox(1)',
    'http://example.com',
    '//evil.example',
    '/a\\b',
    'https://user:pass@example.com',
    'mailto:a@b.com?subject=hi',
    'https://example.com/' + 'a'.repeat(2050),
  ]) {
    assert.equal(validateRichTextLinkHref(bad), '', `expected rejection for ${bad}`)
  }
})

test('parseRichTextBlocks keeps safe links and drops unsafe hrefs and codeBlock links', () => {
  const raw = JSON.stringify({
    type: 'doc',
    content: [
      {
        type: 'paragraph',
        content: [
          { type: 'text', text: 'Safe', marks: [{ type: 'link', attrs: { href: 'https://example.com' } }] },
          { type: 'text', text: 'Unsafe', marks: [{ type: 'link', attrs: { href: 'javascript:alert(1)' } }] },
        ],
      },
      {
        type: 'codeBlock',
        content: [
          { type: 'text', text: 'code', marks: [{ type: 'link', attrs: { href: 'https://example.com' } }] },
        ],
      },
    ],
  })
  const blocks = parseRichTextBlocks(raw)
  assert.ok(blocks)
  assert.equal(blocks[0].runs[0].href, 'https://example.com')
  assert.equal(blocks[0].runs[1].href, undefined)
  assert.equal(blocks[1].runs[0].href, undefined)
})
