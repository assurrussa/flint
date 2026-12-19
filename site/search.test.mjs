import assert from 'node:assert/strict'
import test from 'node:test'
import { markdown } from './content.mjs'
import { search, sections } from './search.mjs'

const text = '# flint\n\nFlint uses RenderGrid\n\n## Functions\n\n### RenderForm\n\n[Source](../forms.go)\n\n```go\nfunc RenderForm()\n```\n\n### RenderGrid\n\nSearch'
const entries = sections('/reference/go/flint', text, markdown(text).headings)

test('search selects the correct local anchor for symbols, including qualified Go names', () => {
  const [item] = search(entries, 'flint.RenderForm')
  assert.equal(item.url, '/reference/go/flint#renderform')
  assert.equal(item.group, 'flint › Functions')
  assert.equal(item.excerpt, 'Source func RenderForm()')
  assert.equal(search(entries, 'rendergrid')[0].title, 'RenderGrid')
  assert.deepEqual(search(entries, 'Functions Grid').map(x => x.title), ['RenderGrid'])
})

test('empty and missing queries have no results and terms are literal', () => {
  for (const value of [' ', '.', 'NotHere', '.*', '(.+)+']) assert.deepEqual(search(entries, value), [])
  assert.equal(search(entries, 'RenderForm()').length, 1)
  assert.equal(search(entries, 'flint').length, 1)
})
