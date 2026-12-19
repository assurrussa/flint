import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { ReloadOptions } from '@inertiajs/core'

import { gridActions, gridLinks, gridProps, rowControlGroups, type GridState } from '../src/shared/standaloneGrid.ts'

test('standard row controls match the panel and custom actions keep their label', () => {
  const actions = ['view', 'edit', 'restore', 'delete', 'publish', 'constructor'].map(key => ({
    key, label: 'Label ' + key, url: '/admin/' + key,
  }))
  const groups = rowControlGroups({ id: '1', values: {}, actions }, text => text)
  assert.deepEqual(groups.map(group => [group.overflow, group.controls.length]), [[false, 4], [true, 2]])
  const controls = groups.flatMap(group => group.controls)
  assert.deepEqual(controls.map(ctrl => ctrl.icon), ['eye', 'pencil', 'refresh', 'trash', undefined, undefined])
  for (const { action, attrs, style } of controls.slice(0, 4)) {
    assert.deepEqual(attrs, { 'aria-label': action.label, title: action.label })
    assert.equal(style.includes('flint-list-action-danger'), action.key === 'delete')
  }
})

test('a host can pick a panel icon or move a standard action into the row menu', () => {
  const t = (text: string) => 'Localized ' + text
  const actions = [
    { key: 'review', icon: 'check', label: 'Review', url: '/admin/review' },
    { key: 'delete', label: 'Remove', method: 'DELETE' as const, url: '/admin/posts/1', overflow: true },
    { key: 'custom', icon: '__proto__', label: 'Custom', url: '/admin/custom' },
  ]
  const [inline, menu] = rowControlGroups({ id: '1', values: {}, actions }, t)
  assert.deepEqual(inline.controls.map(control => control.icon), ['check'])
  assert.equal(inline.controls[0].attrs.title, 'Localized Review')
  assert.deepEqual(menu.controls.map(control => control.icon), ['trash', undefined])
  assert.equal(menu.controls[1].label, 'Localized Custom')
  const grid = { title: 'Posts', emptyLabel: 'Empty', columns: [{ key: 'name', label: 'Name' }],
    links: [actions[0]], rows: [{ id: '2', values: { name: 'Name' } }] }
  assert.equal(gridLinks(grid, t)?.[0].icon, 'check')
  const table = gridProps({ ...grid, titles: { ru: 'Публикации' } }, 'ru', t)
  assert.equal(table.label, 'Публикации')
  assert.equal(table.columns[0].label, 'Localized Name')
  assert.equal(table.rows[0].values.name, 'Name')
})

const action = {
  key: 'restore', label: 'Restore', method: 'POST' as const,
  url: '/admin/posts/5/restore', body: { revision: '27' },
}

function setup(t: TestContext) {
  Object.defineProperty(globalThis, 'window', { configurable: true, value: {
    location: { href: 'https://example.test/admin/posts?trash=1' },
  } })
  t.after(() => { Reflect.deleteProperty(globalThis, 'window') })
  const states: GridState[] = []
  const reload = t.mock.fn((options: ReloadOptions = {}) => options.onStart?.())
  const actions = gridActions({ reload, visit: t.mock.fn() }, next => states.push(next))
  return { actions, states, reload }
}

test('grid sends the host command once and waits for the new list', async t => {
  const { actions, states, reload } = setup(t)
  const send = t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 204 }))
  const result = actions.run(action, null)
  await new Promise(resolve => setImmediate(resolve))
  assert.equal(reload.mock.callCount(), 1)
  await actions.run(action, null)
  assert.equal(send.mock.callCount(), 1)
  const [url, options] = send.mock.calls[0]!.arguments
  assert.equal(url, 'https://example.test/admin/posts/5/restore')
  assert.equal(options.method, 'POST')
  assert.deepEqual(JSON.parse(options.body), { revision: '27' })
  assert.equal(states.at(-1)?.busy, true)
  const [visit] = reload.mock.calls[0]!.arguments
  visit.onBeforeUpdate()
  visit.onSuccess()
  visit.onFinish()
  await result
  assert.equal(states.at(-1)?.busy, false)
  assert.equal(states.at(-1)?.error, undefined)
})

test('a cancelled or failed grid reload releases busy state without replaying the write', { timeout: 3000 }, async t => {
  const { actions, states, reload } = setup(t)
  const send = t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 204 }))
  for (const fail of [
    () => {}, // A host can veto inertia:before without onFinish.
    visit => { visit.onStart(); visit.onCancel(); visit.onFinish() },
    visit => { visit.onStart(); visit.onNetworkError(); visit.onFinish() },
    visit => { visit.onStart(); visit.onSuccess(); visit.onFinish() }, // ignored async response
    () => { throw Error('interrupted') },
  ]) {
    reload.mock.mockImplementationOnce(fail)
    await actions.run(action, null)
    assert.deepEqual(states.at(-1), { busy: false, error: 'Saved. Reload the list to see the changes.', saved: true })
  }
  assert.equal(send.mock.callCount(), 5)
})

test('grid reports Laravel validation and conflict details from the host without retrying', async t => {
  const { actions, states, reload } = setup(t)
  const replies = [
    Response.json({ message: 'Out of range.', errors: { amount: ['Out of range.'], revision: ['Missing revision.'] } }, { status: 422 }),
    Response.json({ message: 'Already restored.' }, { status: 409 }),
    Response.json({ message: 'Private diagnostics' }, { status: 500 }),
  ]
  const send = t.mock.method(globalThis, 'fetch', async () => replies.shift()!)
  for (const message of ['Out of range. Missing revision.', 'Already restored.', 'The result could not be confirmed. Check the record before retrying.']) {
    await actions.run(action, null)
    assert.equal(states.at(-1)?.error, message)
  }
  assert.equal(send.mock.callCount(), 3)
  assert.equal(reload.mock.callCount(), 0)
})

test('grid reports stale commands and discards replies after leaving the page', async t => {
  const { actions, states, reload } = setup(t)
  const send = t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 409 }))
  await actions.run(action, null)
  assert.equal(states.at(-1)?.error, 'The record changed. Reload the list.')
  const result = actions.run(action, null)
  const count = states.length
  actions.dispose()
  await result
  assert.equal(send.mock.calls[1]!.arguments[1].signal.aborted, true)
  assert.equal(states.length, count)
  assert.equal(reload.mock.callCount(), 0)
})
