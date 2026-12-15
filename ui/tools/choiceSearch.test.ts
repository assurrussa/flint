import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate } from 'node:timers/promises'

import { createChoicePicker, initialChoicePicker, pickerView, type ChoicePickerProps, type ChoiceValue } from '../src/shared/choiceSearch.ts'
import type { FieldChoice } from '../src/shared/contracts.ts'

function pickerFor(props: ChoicePickerProps) {
  let state = initialChoicePicker()
  const picker = createChoicePicker(next => { state = next })
  return {
    picker,
    view: (value?: ChoiceValue) => pickerView(state, props, value, 'en'),
    current: () => state,
  }
}

test('local search matches the translated option shown to the user', () => {
  const props = { id: 'subject', choices: [{ value: '1', label: 'Design', labels: { ru: 'Дизайн' } }] }
  const state = { ...initialChoicePicker(), query: 'диза' }
  assert.equal(pickerView(state, props, null, 'ru').options[0].label, 'Дизайн')
  assert.equal(pickerView(state, props, null, 'en').options.length, 0)
})

const first = { value: '007', label: 'Design' }
const second = { value: '9007199254740993', label: 'Research' }
const disabled = { value: '1', label: 'Retired', disabled: true }

test('multiple choices keep exact string IDs and support replacement at the selection limit', () => {
  const { picker, view } = pickerFor({ id: 'subjects', choices: [first, second, disabled], multiple: true, minItems: 1, maxItems: 2 })
  picker.open()
  assert.equal(view([]).hint, 'Select at least 1.')
  assert.deepEqual(view([]).options, [first, second])
  picker.search(undefined, 'SEARCH')
  assert.deepEqual(view([]).options, [second])
  picker.select(second)
  const one = view([]).add(second)
  assert.deepEqual(one, [second.value])
  assert.deepEqual(view(one).options, [first])
  const two = view(one).add(first)
  assert.deepEqual(two, [second.value, first.value])
  assert.deepEqual(view(two).options, [])
  assert.equal(view(two).notice, 'Selection limit reached (2).')
  const changed = view(two).remove(second.value)
  assert.deepEqual(changed, [first.value])
  assert.deepEqual(view(changed).options, [second])
  assert.deepEqual(view(changed).remove(first.value), [])
})

test('remote searches ignore stale results even when a source ignores cancellation', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { picker, view, current } = pickerFor({ id: 'instructor', nullable: true })
  const stale = Promise.withResolvers<FieldChoice[]>()
  let oldSignal: AbortSignal | undefined
  picker.search((_term, signal) => {
    oldSignal = signal
    return stale.promise
  }, 'first')
  t.mock.timers.tick(200)
  picker.search(async () => [second, disabled], 'second')
  assert.equal(oldSignal?.aborted, true)
  t.mock.timers.tick(200)
  await setImmediate()
  stale.resolve([first])
  await setImmediate()
  assert.deepEqual(view().options, [second])
  picker.move(-1, view().options.length)
  assert.equal(current().index, 0)
  picker.select(second)
  assert.equal(view(second.value).label, second.label)
  assert.equal(view(second.value).open, false)
  const clear = view(second.value).options[0]
  assert.equal(clear.label, 'No selection')
  assert.equal(view(second.value).add(clear), null)
})

test('changing source clears cached labels, aborts older lookups and preserves explicit choices and IDs', async () => {
  const props: ChoicePickerProps = { id: 'members', multiple: true, source: '/alpha', choices: [] }
  const { picker, view } = pickerFor(props)
  const ids = ['1']
  picker.sync(ids, props.choices, undefined, props.source)
  picker.open()
  picker.select({ value: '1', label: 'Alpha' })
  assert.equal(view(ids).selection[0].label, 'Alpha')
  props.source = '/beta'
  picker.sync(ids, props.choices, undefined, props.source)
  assert.deepEqual(view(ids).selection, [{ value: '1', label: 'Unavailable' }])
  const old = Promise.withResolvers<FieldChoice[]>()
  let signal: AbortSignal | undefined
  picker.sync(ids, [], (_, pending) => { signal = pending; return old.promise }, props.source)
  props.source = '/gamma'
  picker.sync(ids, [], async () => [{ value: '1', label: 'Gamma' }], props.source)
  assert.equal(signal?.aborted, true)
  old.resolve([{ value: '1', label: 'Beta' }])
  await setImmediate()
  assert.equal(view(ids).selection[0].label, 'Gamma')
  props.source = '/delta'
  props.choices = [{ value: '1', label: 'Retained draft', disabled: true }]
  picker.sync(ids, props.choices, undefined, props.source)
  assert.deepEqual(view(ids).selection, [{ value: '1', label: 'Retained draft' }])
})

test('batch label lookup ignores stale context and never adds resolved values to choices', async () => {
  const { picker, view, current } = pickerFor({ id: 'instructors', choices: [first], multiple: true })
  const lookup = Promise.withResolvers<FieldChoice[]>()
  let pending: AbortSignal | undefined
  const ids = [first.value, second.value]
  const abort = picker.sync(ids, [first], (missing, signal) => {
    assert.deepEqual(missing, [second.value])
    pending = signal
    return lookup.promise
  })
  abort!()
  assert.equal(pending?.aborted, true)
  picker.sync(ids, [first], async () => [second, disabled])
  await setImmediate()
  lookup.resolve([{ ...second, label: 'Obsolete' }])
  await setImmediate()
  assert.deepEqual(view(ids).selection, [first, second])
  assert.deepEqual(view(ids).options, [])
  assert.deepEqual(current().selected, [second])
  picker.sync(ids, [first], async () => { throw Error('network unavailable') })
  await setImmediate()
  assert.equal(current().lookupFailed, true)
  assert.equal(view(ids).selection[1].label, 'Unavailable')
  assert.deepEqual(view(ids).remove(second.value), [first.value])
  picker.sync([], [first])
  assert.equal(current().lookupFailed, false)
})

test('malformed remote options fail without allowing invalid data into a render or selection', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const { picker, view, current } = pickerFor({ id: 'subjects', multiple: true })
  for (const payload of [[null], [{ value: 1, label: 'Design' }], [{ value: '1', label: {} }]]) {
    picker.search(async () => payload as unknown as FieldChoice[], 'design')
    t.mock.timers.tick(200)
    await setImmediate()
    assert.equal(current().status, 'error')
    assert.deepEqual(view([]).options, [])
    assert.equal(view([]).notice, 'Could not search options.')
    picker.sync(['1'], [], async () => payload as unknown as FieldChoice[])
    await setImmediate()
    assert.equal(current().lookupFailed, true)
  }
})
