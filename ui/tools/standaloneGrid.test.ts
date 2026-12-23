import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { ReloadOptions, Router } from '@inertiajs/core'

import { gridActions, gridControls, gridLinks, gridProps, rowControlGroups, visitGrid, type GridState } from '../src/shared/standaloneGrid.ts'
import { restoreToolbarFocus } from '../src/shared/toolbarFocus.ts'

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

test('mobile grids use declared fields in order and default to all projected columns', () => {
  const keys = Array.from({ length: 12 }, (_, i) => 'column' + i)
  const grid = { title: 'Report', emptyLabel: 'Empty', columns: keys.map(key => ({ key, label: key })),
    rows: [{ id: '1', values: { private: 'hidden' } }] }
  const summaryFields = ['column2', 'column0', 'column5']
  const table = gridProps({ ...grid, summaryFields }, 'en', s => s)
  assert.deepEqual(table.summaryFields, summaryFields)
  assert.deepEqual(Object.keys(table.rows[0].values), keys)
  assert.deepEqual(gridProps(grid, 'en', s => s).summaryFields, keys)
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
  const visit = t.mock.fn()
  const actions = gridActions({ reload, visit }, next => states.push(next))
  return { actions, states, reload, visit }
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

test('a grid uses resource display rules and keeps just the applied public selection', () => {
  const t = (value: string) => value
  const grid = {
    title: 'Posts', emptyLabel: 'Empty', columns: [
      { key: 'archived', label: 'Archived' }, { key: 'author', label: 'Author' },
      { key: 'time', label: 'Time', format: 'timestamp' as const }, { key: 'constructor', label: 'Missing' },
    ], rows: [{ id: '1', values: { archived: false, author: null, time: '2026-01-01T01:23:45Z' } }],
    searchable: true, filters: [{ key: 'stage', label: 'Stage', kind: 'select', choices: [{ value: 'review', label: 'Review' }] }],
    pageSizes: [10, 25], selection: {
      url: '/office/posts?trash=1&filter.stage=review&filter.search=R%26D&sort=-time&page=2&cursor=old',
      sort: 'time', desc: true, filters: { stage: 'review' }, search: 'R&D', pageSize: 10,
    },
  }
  const table = gridProps(grid, 'en', t)
  assert.equal(table.rows[0].values.archived, 'No')
  assert.equal(table.rows[0].values.author, '—')
  assert.equal(table.rows[0].values.constructor, '—')
  assert.match(table.rows[0].values.time, /:45/)
  assert.equal(table.sort?.direction, 'descending')
  assert.equal(table.pager?.sizes?.[1].url, '/office/posts?filter.search=R%26D&filter.stage=review&perPage=25&sort=-time&trash=1')
  const controls = gridControls(grid, t)
  assert.equal(controls.applied[0].value, 'Review')
  assert.equal(controls.searchURL('  '), '/office/posts?filter.stage=review&sort=-time&trash=1')
  assert.equal(controls.sortURL({ key: 'time', direction: 'ascending' }), '/office/posts?filter.search=R%26D&filter.stage=review&sort=time&trash=1')
  assert.equal(controls.filterURL(), '/office/posts?filter.search=R%26D&sort=-time&trash=1')
  const form = new FormData()
  form.append('filter.stage', 'review')
  form.append('filter.unrelated', 'private')
  assert.equal(controls.filterURL(form), '/office/posts?filter.search=R%26D&filter.stage=review&sort=-time&trash=1')
  const empty = gridProps({ ...grid, rows: [], reset: '/office/posts?page=1' }, 'en', t)
  assert.equal(empty.emptyLabel, 'No records on this page.')
  assert.equal(empty.pager?.first, '/office/posts?page=1')
})

test('a grid reset restores focus once and only on its own response', t => {
  const body = {}
  const trigger = {}
  const focus = t.mock.fn()
  const doc = { body, activeElement: trigger, querySelector: () => ({ focus }) }
  Object.defineProperty(globalThis, 'document', { configurable: true, value: doc })
  t.after(() => { Reflect.deleteProperty(globalThis, 'document') })

  function navigate(component = 'Flint/Grid', path = '/office/posts', move = false) {
    doc.activeElement = trigger
    const grid = { selection: { url: path + '?trash=1' } }
    const visit: Router['visit'] = (_, options) => {
      if (move) doc.activeElement = {}
      options?.onBeforeUpdate?.({ component, props: { grid } } as never)
    }
    visitGrid({ visit }, '/office/posts?trash=1', 'filters')
    doc.activeElement = body
    restoreToolbarFocus(grid)
    restoreToolbarFocus(grid)
  }
  navigate('Flint/Form')
  navigate('Flint/Grid', '/office/products')
  navigate('Flint/Grid', '/office/posts', true)
  assert.equal(focus.mock.callCount(), 0)
  navigate()
  assert.equal(focus.mock.callCount(), 1)
})

test('an interrupted last-page correction does not repeat a command or retry indefinitely', { timeout: 3000 }, async t => {
  const { actions, states, reload, visit } = setup(t)
  const send = t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 204 }))
  const reset = '/admin/posts?page=1&trash=1'
  reload.mock.mockImplementationOnce(options => {
    options.onStart()
    options.onBeforeUpdate()
    options.onSuccess({ props: { grid: { reset } } })
    options.onFinish()
  })
  await actions.run(action, null)
  assert.equal(visit.mock.calls[0].arguments[0], reset)
  assert.equal(visit.mock.calls[0].arguments[1].replace, true)
  assert.equal(send.mock.callCount(), 1)
  assert.equal(visit.mock.callCount(), 1)
  assert.deepEqual(states.at(-1), { busy: false, error: 'Saved. Reload the list to see the changes.', saved: true })
})

test('gridControls maps date, checkbox, and multiselect filters and formats applied chips', () => {
  const t = (value: string) => value
  const grid = {
    title: 'Items',
    emptyLabel: 'Empty',
    columns: [{ key: 'name', label: 'Name' }],
    rows: [],
    filters: [
      { key: 'since', label: 'Since', kind: 'text', inputType: 'date' },
      { key: 'active', label: 'Active', kind: 'checkbox' },
      { key: 'tags', label: 'Tags', kind: 'multiselect', choices: [{ value: 'go', label: 'Go' }, { value: 'vue', label: 'Vue' }] },
    ],
    selection: {
      url: '/admin/items?filter.active=true&filter.since=2026-06-15&filter.tags=go%2Cvue',
      filters: { since: '2026-06-15', active: 'true', tags: 'go,vue' },
    },
  }
  const controls = gridControls(grid, t)
  assert.deepEqual(controls.fields.map(f => f.kind), ['date', 'toggle', 'multiselect'])
  assert.deepEqual(controls.applied, [
    { key: 'since', label: 'Since', value: '2026-06-15' },
    { key: 'active', label: 'Active', value: 'Yes' },
    { key: 'tags', label: 'Tags', value: 'Go, Vue' },
  ])
})
