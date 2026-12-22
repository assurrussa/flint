import assert from 'node:assert/strict'
import test from 'node:test'

import { acceptText, textLimit } from '../src/form/length.ts'

test('Unicode limits, paste and legacy corrections', () => {
  const field = { maxLength: 3, strictLimit: true }
  assert.equal(textLimit({}, 'unlimited'), undefined)
  assert.equal(textLimit(field, 'я🪶a')?.visible, false)
  assert.equal(textLimit({ ...field, counter: true }, 'я🪶a')?.label, '0 left · Limit 3')
  assert.equal(textLimit(field, 'abc', true)?.label, 'Text rejected. Limit 3.')
  assert.equal(textLimit(field, '12345')?.label, 'Shorten by 2 · Limit 3')
  assert.equal(textLimit(field, '12345')?.remaining, -2)
  const input = { value: 'я🪶a!' }
  assert.equal(acceptText(field, 'я', input), false)
  assert.equal(input.value, 'я')
  input.value = 'я🪶a!'
  assert.equal(acceptText(field, 'я🪶a!!', input), true)
  assert.equal(acceptText({ ...field, strictLimit: false }, 'я', input), true)
  assert.equal(textLimit(field, input.value)?.over, true)
  assert.equal(input.value, 'я🪶a!')
})
