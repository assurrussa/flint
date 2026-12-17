import assert from 'node:assert/strict'
import { test } from 'node:test'
import { customFieldValue } from '../src/shared/customField.ts'

test('custom MultiSelect keeps selections, an empty selection and null distinct', () => {
  for (const value of [['red', 'green'], [], null]) {
    assert.deepEqual(customFieldValue('multiselect', value), value)
  }
  assert.equal(customFieldValue('multiselect', ['red', false]), null)
})

test('custom scalar controls exclude relationship arrays and preserve JSON', () => {
  const json = ['title', false, { items: [1] }]
  assert.deepEqual(customFieldValue('json', json), json)
  assert.equal(customFieldValue('text', ['id']), null)
  assert.equal(customFieldValue('text', 'ABC-123'), 'ABC-123')
  assert.equal(customFieldValue('integer', 0), 0)
  assert.equal(customFieldValue('boolean', false), false)
  assert.equal(customFieldValue('select', undefined), null)
})
