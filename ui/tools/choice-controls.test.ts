import assert from 'node:assert/strict'
import test from 'node:test'
import { choiceControlValues } from '../src/shared/choiceSearch.ts'

test('single choice controls cannot shadow a native string key', () => {
  assert.deepEqual(choiceControlValues([{ value: '7', label: 'Numeric key' }], '7'), {
    placeholder: '', none: 'none',
  })
  const values = ['', '-', 'none', 'none-']
  const choices = values.map(value => ({ value, label: value }))
  const controls = choiceControlValues(choices, 'none--')
  assert(!values.includes(controls.placeholder))
  assert(!values.includes(controls.none))
  assert.notEqual(controls.none, 'none--')
  assert.notEqual(controls.placeholder, controls.none)
})
