import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import {
  actionButtonView, createActionButton, type ActionDescriptor, type RecordActionButtonProps,
} from '../src/shared/actionButton.ts'
import { actionFields, actionPayload, actionSummary, newActionDraft } from '../src/shared/recordActions.ts'

const collectionUrl = '/admin/tickets'
const bulkUrl = collectionUrl + '/bulk-actions/move'
const grant = (id: string, revision = '1') => ({ id, revision, url: collectionUrl + '/' + id + '/actions/move' })
const locked = { ...grant('4'), disabled: 'Closed.', disabledLabels: { ru: 'Закрыто.' } }
const descriptor: ActionDescriptor = {
  collectionUrl, bulkUrl,
  action: {
    key: 'move', label: 'Move', labels: { ru: 'Перенести' }, confirm: 'Move tickets?', bulk: true,
    form: {
      fields: [{ key: 'queue', label: 'Queue', kind: 'select', required: true,
        nullable: false, read: true, filter: false, create: true, update: false }],
      choices: { queue: [{ label: 'Support', value: 'support' }, { label: 'Billing', value: 'billing' }] },
    },
  },
  rows: [grant('1'), grant('2'), grant('3'), locked],
}
const selectedIds = ['3', '2', '1', '4', '5']
const action = { action: descriptor, selectedIds }
const trigger = {} as HTMLElement

function setup(t: TestContext, ...responses: (Response | Error)[]) {
  const location = { href: 'https://app.test/admin/desk?page=2' }
  const globals = { document: { querySelector: () => null }, window: { location } }
  for (const [name, value] of Object.entries(globals)) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => {
      if (previous) Object.defineProperty(globalThis, name, previous)
      else Reflect.deleteProperty(globalThis, name)
    })
  }
  const requests: { url: string, body: unknown }[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    requests.push({ url, body: JSON.parse(String(init.body)) })
    const result = responses.shift()
    if (result instanceof Error) throw result
    return result
  })
  const button = createActionButton()
  const unsubscribe = button.subscribe(() => {})
  t.after(unsubscribe)
  return { button, unsubscribe, requests, location }
}

await ensureLocale('ru')

test('public controls only use server grants, preserve the selection order and omit protected reasons', () => {
  const control = actionButtonView(action, 'ru')!.control!
  assert.equal(control.label, 'Перенести 3 из 5')
  assert.equal(control.url, bulkUrl)
  assert.deepEqual(control.records.map(row => row.id), ['3', '2', '1'])
  assert.deepEqual(control.skipped, [{ id: '4', reason: 'Закрыто.' }, {}])
  assert.equal(actionSummary(newActionDraft(control)).hidden, 1)
  assert.equal(actionButtonView({ ...action, selectedIds: ['4'] }, 'en')?.control?.disabled, 'Closed.')
  assert.equal(actionButtonView({ action: descriptor, recordId: '5' }, 'en'), undefined)
  assert.equal(actionButtonView({ ...action, action: null }, 'en'), undefined)
  assert.equal(actionButtonView({ ...action, recordId: '1' }, 'en'), undefined)
  assert.equal(actionButtonView({ ...action, action: { ...descriptor, bulkUrl: undefined } }, 'en'), undefined)
  for (const ids of [[], ['1', '1'], Array.from({ length: 101 }, (_, i) => String(i))]) {
    assert.equal(actionButtonView({ ...action, selectedIds: ids }, 'en'), undefined)
  }
  const all = Array.from({ length: 100 }, (_, i) => grant(String(i + 1)))
  const many = actionButtonView({ action: { ...descriptor, rows: all }, selectedIds: all.map(item => item.id) }, 'en')
  assert.equal(actionSummary(newActionDraft(many!.control!)).remaining.length, 94)
})

test('a one-item bulk confirmation still sends records, a single action without a form sends no values', () => {
  const plain = { ...descriptor, action: { ...descriptor.action, form: undefined } }
  const single = actionButtonView({ action: plain, recordId: '1' }, 'en')!.control!
  const bulk = actionButtonView({ action: plain, selectedIds: ['1'] }, 'en')!.control!
  assert.equal(single.url, grant('1').url)
  assert.deepEqual(actionPayload(single, newActionDraft(single)), { revision: '1', confirmed: true })
  assert.equal(bulk.url, bulkUrl)
  assert.deepEqual(actionPayload(bulk, newActionDraft(bulk)), { records: [{ id: '1', revision: '1' }], confirmed: true })
})

test('409 retains input, drops inaccessible records and never admits newly eligible IDs or retries by itself', async t => {
  const { button, requests } = setup(t, Response.json({}, { status: 409 }), Response.json({ location: collectionUrl }))
  const next = { ...descriptor, rows: [grant('1', '3'), grant('3'), grant('4'), grant('5'), grant('6')] }
  const events: string[] = []
  const props: RecordActionButtonProps = { ...action, onRefresh: async reason => { events.push(reason); return next } }
  button.begin(props, trigger)
  button.change('queue', 'billing')
  props.selectedIds = ['4', '6']
  await Promise.all([button.submit(props), button.submit(props)])
  const draft = button.getState().draft!
  assert.equal(draft.previousCount, 3)
  assert.deepEqual(draft.control.records, [{ id: '3', revision: '1' }, { id: '1', revision: '3' }])
  assert.deepEqual(draft.values, { queue: 'billing' })
  assert.deepEqual(requests, [{ url: 'https://app.test' + bulkUrl, body: {
    confirmed: true, records: ['3', '2', '1'].map(id => ({ id, revision: '1' })), values: draft.values,
  } }])
  assert.deepEqual(events, ['conflict'])
  await button.submit({ ...props, action: next })
  assert.deepEqual(requests[1].body, { confirmed: true, records: draft.control.records, values: draft.values })
  assert.deepEqual(events, ['conflict', 'success'])
  assert.equal(button.getState().draft, undefined)
})

test('single action validation retains input and reports the server error on the matching field', async t => {
  const { button, requests } = setup(t, Response.json({ errors: { queue: 'Invalid queue.' } }, { status: 422 }))
  const props = { action: descriptor, recordId: '2', onRefresh: async () => assert.fail() }
  button.begin(props, trigger)
  button.change('queue', 'support')
  await button.submit(props)
  assert.deepEqual(requests[0].body, { confirmed: true, revision: '1', values: { queue: 'support' } })
  assert.equal(requests[0].url, 'https://app.test' + grant('2').url)
  const draft = button.getState().draft!
  assert.equal(draft.validation, 1)
  assert.equal(draft.values.queue, 'support')
  assert.equal(actionFields(draft, 'en')[0].error, 'Invalid queue.')
  button.change('queue', 'billing')
  assert.equal(actionFields(button.getState().draft!, 'en')[0].error, undefined)
  button.cancel()
  assert.equal(button.getState().draft, undefined)
})

for (const status of [403, 404]) test(status + ' discards the unavailable action even when a refresh fails', async t => {
  const { button, requests } = setup(t, Response.json({}, { status }))
  const props: RecordActionButtonProps = { ...action, action: { ...descriptor }, onRefresh: async () => { throw new Error() } }
  button.begin(props, trigger)
  await button.submit(props)
  assert.equal(button.getState().retry?.reason, 'denied')
  button.begin(props, trigger)
  assert.equal(button.getState().draft, undefined)
  await button.submit(props)
  await button.refresh({ ...props, onRefresh: async () => null })
  assert.equal(button.getState().retry, undefined)
  assert.equal(button.getState().busy, false)
  assert.equal(requests.length, 1)
})

test('a stale descriptor only offers a read and does not replace the observed version', async t => {
  const { button, requests } = setup(t)
  const stale = { ...descriptor, rows: [{ id: '1', revision: '1', stale: true }, grant('2')] }
  const events: string[] = []
  const props: RecordActionButtonProps = {
    ...action, action: stale, onRefresh: async reason => { events.push(reason); return descriptor },
  }
  assert.equal(actionButtonView(props, 'en')?.stale, true)
  button.begin(props, trigger)
  await button.submit(props)
  await button.refresh(props)
  assert.deepEqual(requests, [])
  assert.deepEqual(events, ['stale'])
})

test('a failed refresh after success only retries the read', async t => {
  const { button, requests } = setup(t, Response.json({ location: collectionUrl }))
  const events: string[] = []
  const props: RecordActionButtonProps = { ...action, onRefresh: async reason => {
    events.push(reason)
    if (events.length === 1) throw new Error()
    return descriptor
  } }
  button.begin(props, trigger)
  await button.submit(props)
  assert.equal(button.getState().retry?.reason, 'success')
  assert.equal(button.getState().draft, undefined)
  button.begin(props, trigger)
  await button.submit(props)
  await Promise.all([button.refresh(props), button.refresh(props)])
  assert.deepEqual(events, ['success', 'success'])
  assert.equal(requests.length, 1)
})

test('a failed conflict refresh preserves the draft until a successful read', async t => {
  const { button, requests } = setup(t, Response.json({}, { status: 409 }))
  const props = { ...action, onRefresh: async () => { throw new Error() } }
  button.begin(props, trigger)
  button.change('queue', 'support')
  await button.submit(props)
  assert.equal(button.getState().retry?.reason, 'conflict')
  await button.refresh({ ...props, onRefresh: async () => descriptor })
  assert.equal(button.getState().draft?.values.queue, 'support')
  assert.equal(button.getState().draft?.previousCount, 3)
  assert.equal(requests.length, 1)
})

test('an uncertain write blocks another mutation until the current state has been checked', async t => {
  const { button, requests } = setup(t, new Error(), Response.json({}), Response.json({}, { status: 500 }))
  const events: string[] = []
  const props: RecordActionButtonProps = { ...action, onRefresh: async reason => { events.push(reason); return null } }
  for (let count = 1; count <= 3; count++) {
    button.begin(props, trigger)
    await button.submit(props)
    assert.equal(button.getState().retry?.reason, 'unknown')
    button.begin(props, trigger)
    await button.submit(props)
    assert.equal(requests.length, count)
    await button.refresh(props)
  }
  assert.deepEqual(events, ['unknown', 'unknown', 'unknown'])
})

test('an unmounted control ignores late responses', async t => {
  const { button, unsubscribe } = setup(t, Response.json({ location: collectionUrl }))
  const events: string[] = []
  const props: RecordActionButtonProps = { ...action, onRefresh: async reason => { events.push(reason); return null } }
  button.begin(props, trigger)
  const pending = button.submit(props)
  unsubscribe()
  await pending
  assert.deepEqual(events, [])
})

test('a cleared select does not recover its initial value during repeated conflict checks', async t => {
  const { button, requests } = setup(t, Response.json({}, { status: 409 }), Response.json({ location: collectionUrl }))
  const form = { ...descriptor.action.form!, initialValues: { queue: 'support' } }
  const current = { ...descriptor, action: { ...descriptor.action, form } }
  const props = { action: current, recordId: '1', onRefresh: async () => ({
    ...current, rows: [{ id: '1', revision: '2', stale: true }],
  }) }
  button.begin(props, trigger)
  assert.equal(button.getState().draft?.values.queue, 'support')
  button.change('queue', null)
  await button.submit(props)
  assert.equal(button.getState().retry?.reason, 'conflict')
  assert.equal(requests.length, 1)
  const fresh = { ...current, rows: [grant('1', '3')] }
  const refreshed = { ...props, action: fresh, onRefresh: async () => fresh }
  await button.refresh(refreshed)
  assert.deepEqual(button.getState().draft?.values, {})
  await button.submit(refreshed)
  assert.deepEqual(requests[1].body, { confirmed: true, revision: '3', values: {} })
})

for (const bulk of [true, false]) test((bulk ? 'bulk' : 'single') + ' failures block overlapping buttons until a read', async t => {
  const { button, requests } = setup(t, new Error())
  const adjacent = createActionButton()
  t.after(adjacent.subscribe(() => {}))
  const unrelated = { action: descriptor, recordId: '3' }
  const singleTarget = { action: descriptor, recordId: '1', onRefresh: async () => descriptor }
  const bulkTarget = { ...action, selectedIds: ['1', '2'], onRefresh: async () => descriptor }
  const [source, target] = bulk ? [bulkTarget, singleTarget] : [singleTarget, bulkTarget]
  button.begin(source, trigger)
  await button.submit(source)
  assert.equal(button.getState().retry?.reason, 'unknown')
  const pending = adjacent.getState().pending
  assert.equal(actionButtonView(unrelated, 'en', pending)?.control?.disabled, undefined)
  assert.equal(actionButtonView(target, 'en', pending)?.control?.disabled, 'Refresh the list before continuing.')
  adjacent.begin(target, trigger)
  await adjacent.submit(target)
  assert.equal(adjacent.getState().draft, undefined)
  assert.equal(requests.length, 1)
  await button.refresh(source)
  assert.equal(adjacent.getState().pending.length, 0)
  adjacent.begin(target, trigger)
  assert.ok(adjacent.getState().draft)
})

for (const status of [403, 404]) test(status + ' retires only the rejected grants on the old page', async t => {
  const { button, requests } = setup(t, Response.json({}, { status }))
  const old = { ...descriptor }
  const props = { action: old, recordId: '1', onRefresh: async () => old }
  button.begin(props, trigger)
  await button.submit(props)
  assert.equal(button.getState().retry, undefined)
  assert.equal(button.getState().message, undefined)
  assert.equal(actionButtonView({ ...action, action: old }, 'en')?.stale, true)
  assert.equal(actionButtonView({ action: old, recordId: '2' }, 'en')?.control?.disabled, undefined)
  button.cancel()
  button.begin(props, trigger)
  await button.submit(props)
  assert.equal(requests.length, 1)
  assert.equal(actionButtonView(action, 'en')?.control?.records.length, 3)
})

test('a refused destination does not prevent a new form for an authorized row after a successful read', async t => {
  const { button, requests } = setup(t, Response.json({}, { status: 403 }), Response.json({ location: collectionUrl }))
  const fresh = { ...descriptor, rows: [grant('1')] }
  const props = { action: { ...descriptor }, recordId: '1', onRefresh: async () => fresh }
  button.begin(props, trigger)
  button.change('queue', 'billing')
  await button.submit(props)
  assert.equal(button.getState().retry, undefined)
  assert.equal(button.getState().draft, undefined)
  assert.equal(button.getState().pending.length, 0)
  const current = { ...props, action: fresh }
  await button.submit(current)
  assert.equal(requests.length, 1)
  button.begin(current, trigger)
  assert.deepEqual(button.getState().draft?.values, {})
  button.change('queue', 'support')
  await button.submit(current)
  assert.equal(requests.length, 2)
  assert.deepEqual(requests[1].body, { confirmed: true, revision: '1', values: { queue: 'support' } })
})
