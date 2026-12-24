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

test('parseRichTextBlocks parses tables and preserves nested bold, italic, and safe link marks', () => {
  const raw = JSON.stringify({
    type: 'doc',
    content: [
      {
        type: 'table',
        content: [
          {
            type: 'tableRow',
            content: [
              { type: 'tableHeader', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Name' }] }] },
              { type: 'tableHeader', content: [{ type: 'paragraph', content: [{ type: 'text', text: 'Docs' }] }] },
            ],
          },
          {
            type: 'tableRow',
            content: [
              {
                type: 'tableCell',
                content: [{
                  type: 'paragraph',
                  content: [{
                    type: 'text',
                    text: 'Flint',
                    marks: [
                      { type: 'bold' },
                      { type: 'italic' },
                      { type: 'link', attrs: { href: 'https://example.com/flint' } },
                    ],
                  }],
                }],
              },
              {
                type: 'tableCell',
                content: [{
                  type: 'paragraph',
                  content: [{
                    type: 'text',
                    text: 'Bad',
                    marks: [{ type: 'link', attrs: { href: 'javascript:alert(1)' } }],
                  }],
                }],
              },
            ],
          },
        ],
      },
    ],
  })
  const blocks = parseRichTextBlocks(raw)
  assert.ok(blocks)
  assert.equal(blocks.length, 1)
  assert.equal(blocks[0].type, 'table')
  assert.ok(blocks[0].rows)
  assert.equal(blocks[0].rows[0][0].header, true)
  assert.equal(blocks[0].rows[0][0].runs[0].text, 'Name')
  const linked = blocks[0].rows[1][0].runs[0]
  assert.equal(linked.text, 'Flint')
  assert.equal(linked.bold, true)
  assert.equal(linked.italic, true)
  assert.equal(linked.href, 'https://example.com/flint')
  assert.equal(blocks[0].rows[1][1].runs[0].href, undefined)
})

test('parseRichTextBlocks separates multiple paragraphs inside a listItem with hardBreak', () => {
  const raw = JSON.stringify({
    type: 'doc',
    content: [
      {
        type: 'bulletList',
        content: [
          {
            type: 'listItem',
            content: [
              { type: 'paragraph', content: [{ type: 'text', text: 'First line' }] },
              { type: 'paragraph', content: [{ type: 'text', text: 'Second line' }] },
            ],
          },
        ],
      },
    ],
  })
  const blocks = parseRichTextBlocks(raw)
  assert.ok(blocks)
  assert.equal(blocks.length, 1)
  assert.equal(blocks[0].type, 'listItem')
  assert.deepEqual(blocks[0].runs, [
    { text: 'First line' },
    { text: '', hardBreak: true },
    { text: 'Second line' },
  ])
})
