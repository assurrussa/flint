import assert from 'node:assert/strict'
import test from 'node:test'
import { insertCodeTab, tokenizeCode } from '../src/shared/code.ts'
import {
  appendTags, coerceRepeaterSubfieldValue, duplicateKeyValueKeys, isValidHexColor, normalizeHexColor, objectToPairs, pairsToObject,
} from '../src/shared/extraFields.ts'
import { applyRules } from '../src/shared/formRules.ts'
import { listFilterURL, parseMultiFilter } from '../src/shared/list.ts'
import { applyMarkdownCommand, parseMarkdown, safeMarkdownHref } from '../src/shared/markdown.ts'
import type { Field } from '../src/shared/contracts.ts'

test('parseMarkdown parses headings, lists, code, links and blocks raw HTML/javascript URLs', () => {
  const blocks = parseMarkdown('# Title\n\nHello **world** and [safe](https://example.com) and [xss](javascript:alert(1)) <script>alert(1)</script>\n\n- one\n- two\n\n```go\nfmt.Println("hi")\n```')
  assert.equal(blocks[0]?.type, 'heading')
  assert.equal(blocks[1]?.type, 'paragraph')
  if (blocks[1]?.type === 'paragraph') {
    const links = blocks[1].children.filter(c => c.type === 'link')
    assert.equal(links.length, 1)
    assert.equal(links[0]?.type === 'link' && links[0].href, 'https://example.com/')
    const texts = blocks[1].children.filter(c => c.type === 'text').map(c => c.text).join('')
    assert.ok(texts.includes('<script>alert(1)</script>'))
  }
  assert.equal(blocks[2]?.type, 'list')
  assert.equal(blocks[3]?.type, 'code')
  assert.equal(safeMarkdownHref('javascript:alert(1)'), undefined)
  assert.equal(safeMarkdownHref('data:text/html,<h1>x</h1>'), undefined)
  assert.equal(safeMarkdownHref('/\\evil.com'), undefined)
  assert.equal(safeMarkdownHref('//evil.com'), undefined)
  assert.equal(safeMarkdownHref('/admin/posts'), '/admin/posts')
  assert.equal(applyMarkdownCommand('hello', 0, 5, 'bold').value, '**hello**')

  // Must terminate cleanly on standalone CR and Unicode line separators (no infinite loop).
  const crBlocks = parseMarkdown('alpha\rbeta\u2028gamma\u2029delta')
  assert.ok(crBlocks.length >= 1)
})

test('tokenizeCode highlights keywords, strings, comments, numbers, and insertCodeTab indents', () => {
  const goTokens = tokenizeCode('package main // hi\nconst x = 42', 'go')
  assert.equal(goTokens[0]?.[0]?.kind, 'keyword')
  assert.ok(goTokens[0]?.some(t => t.kind === 'comment'))
  assert.ok(goTokens[1]?.some(t => t.kind === 'number' && t.text === '42'))

  const sqlTokens = tokenizeCode("SELECT 'ok' -- note", 'sql')
  assert.equal(sqlTokens[0]?.[0]?.kind, 'keyword')
  assert.ok(sqlTokens[0]?.some(t => t.kind === 'string'))

  const tabbed = insertCodeTab('abc', 1, 1)
  assert.equal(tabbed.value, 'a  bc')
  assert.equal(tabbed.cursor, 3)
})

test('extraFields helpers normalize colors, pairs, and tags', () => {
  assert.equal(isValidHexColor('#1D56B5'), true)
  assert.equal(isValidHexColor('red'), false)
  assert.equal(normalizeHexColor(' #AABBCC '), '#aabbcc')

  const pairs = objectToPairs({ env: 'prod', region: 'eu' })
  assert.deepEqual({ ...pairsToObject([...pairs, { key: '   ', value: 'ignored' }]) }, { env: 'prod', region: 'eu' })
  const protoSafe = pairsToObject([{ key: '__proto__', value: 'safe' }])
  assert.equal(Object.getPrototypeOf(protoSafe), null)
  assert.equal(protoSafe['__proto__'], 'safe')
  assert.deepEqual([...duplicateKeyValueKeys([{ key: 'a', value: '1' }, { key: ' a ', value: '2' }])], ['a'])

  // Repeater numeric coercion preserves in-progress decimals and finalizes on blur.
  assert.equal(coerceRepeaterSubfieldValue('integer', '42'), 42)
  assert.equal(coerceRepeaterSubfieldValue('float', '1.'), '1.')
  assert.equal(coerceRepeaterSubfieldValue('float', '1.0'), '1.0')
  assert.equal(coerceRepeaterSubfieldValue('float', '1.0', true), 1)
  assert.equal(coerceRepeaterSubfieldValue('float', '1.25'), 1.25)

  assert.deepEqual(appendTags(['go'], 'laravel, go, admin', 3, 10), ['go', 'laravel', 'admin'])
})

test('applyRules evaluates neq, in, not_in, empty, and not_empty operators', () => {
  const fields: Field[] = [
    { key: 'status', label: 'Status', kind: 'select', read: true, create: true, update: true, nullable: false, required: true, filter: false },
    { key: 'note', label: 'Note', kind: 'text', read: true, create: true, update: true, nullable: false, required: false, filter: false },
  ]
  const note = fields[1]!

  const inRule = applyRules(fields, note, { status: 'review' }, 'edit', {
    visibleWhen: { field: 'status', op: 'in', values: ['review', 'published'] },
    requiredWhen: { field: 'status', op: 'neq', equals: 'draft' },
  })
  assert.equal(inRule.concealed, false)
  assert.equal(inRule.required, true)

  const hiddenRule = applyRules(fields, note, { status: 'draft' }, 'edit', {
    visibleWhen: { field: 'status', op: 'not_in', values: ['draft', 'archived'] },
  })
  assert.equal(hiddenRule.concealed, true)

  const emptyRule = applyRules(fields, note, { status: '  ' }, 'edit', {
    visibleWhen: { field: 'status', op: 'empty' },
    requiredWhen: { field: 'status', op: 'not_empty' },
  })
  assert.equal(emptyRule.concealed, false)
  assert.equal(emptyRule.required, false)
})

test('parseMultiFilter and listFilterURL serialize multi-select filters cleanly', () => {
  assert.deepEqual(parseMultiFilter('draft, review, draft, '), ['draft', 'review'])
  const form = new FormData()
  form.set('filter.status', 'draft,review')
  const url = listFilterURL({
    resource: {
      key: 'posts', title: 'Posts', url: '/admin/posts', fields: [],
      filters: [{ key: 'status', label: 'Status', kind: 'multiselect' }],
    },
    filters: {},
  }, form)
  assert.equal(url, '/admin/posts?filter.status=draft%2Creview')
})
