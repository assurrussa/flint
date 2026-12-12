import assert from 'node:assert/strict'
import test from 'node:test'

import { inlineDraft, inlineInput, sameInlineCell, saveInline, type InlineProps } from '../src/shared/inlineEdit.ts'

function product(size: string | null): InlineProps {
  return {
    row: { id: '2', inlineUrl: '/admin/products/2', revision: '4', values: {}, inlineValues: { size } },
    field: {
      key: 'size', label: 'Size', kind: 'select', read: true, create: true, update: true,
      nullable: true, required: false, filter: false,
    },
    choices: [{ value: 'M', label: 'Medium' }],
  }
}

test('a retired select value belongs only to the row that still uses it', () => {
  const props = product('S')
  const other = { ...product('M'), choices: props.choices }
  const input = inlineInput(props)
  assert.equal(input.value, 'S')
  assert.deepEqual(input.options, [{ value: 'M', label: 'Medium' }, { value: 'S', label: 'S' }])
  assert.deepEqual(inlineInput(other).options, [{ value: 'M', label: 'Medium' }])
  assert.deepEqual(inlineInput(product(null)).options, other.choices)
})

test('a refreshed cell retains its draft but cannot silently adopt a newer revision', async () => {
  const draft = inlineDraft(product('S'))
  draft.value = 'M'
  const refreshed = product('S')
  assert.equal(sameInlineCell(refreshed, draft), true)
  assert.equal(sameInlineCell({ ...refreshed, row: { ...refreshed.row, id: '3' } }, draft), false)
  assert.equal(sameInlineCell({ ...refreshed, row: { ...refreshed.row, inlineUrl: '/admin/other/2' } }, draft), false)
  assert.equal(sameInlineCell({ ...refreshed, field: { ...refreshed.field, key: 'title' } }, draft), false)
  refreshed.row.revision = '5'
  const error = await saveInline(refreshed, draft, { reload: () => assert.fail('unexpected reload') })
  assert.equal(error, 'The record changed. Reload the list.')
  assert.equal(draft.revision, '4')
  assert.equal(draft.value, 'M')
})
