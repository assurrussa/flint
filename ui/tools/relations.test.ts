import assert from 'node:assert/strict'
import test from 'node:test'

import { createRelations, createRelationTable, relationLabel, relationRows } from '../src/shared/relations.ts'
import type { ListProps } from '../src/shared/contracts.ts'

const resource = {
  key: 'products', title: 'Products', url: '/office/products', canCreate: false,
  fields: ['name', 'private', 'internal'].map(key => ({
    key, kind: 'text', label: key, labels: { ru: 'Название' }, read: key !== 'private',
    hideOnIndex: key === 'internal', create: false, update: false, required: false, nullable: false, filter: false,
  })),
}
const url = '/office/sellers/2/relations/products'
const page: ListProps = {
  pageSize: 15, page: 1, total: 1, resource,
  rows: [{ id: '42', values: { name: 'Desk', private: 'secret', internal: 'hidden' }, editUrl: '/edit', detachUrl: '/remove' }],
}

test('reading relation metadata stays lazy and refreshes counts and read-only labels after writes', async t => {
  const requests: string[] = []
  t.mock.method(globalThis, 'fetch', async (target: string) => {
    requests.push(target)
    return Response.json({
      relations: [{ key: 'products', title: 'Products', url, count: requests.length - 1 }],
      values: { 'products.name': 'Desk' },
    })
  })
  const tabs = createRelations('/office/sellers/2/relations')
  await createRelations().load()
  await tabs.load()
  assert.equal(relationLabel(tabs.getState().relations[0]!), 'Products (0)')
  await tabs.refresh()
  assert.equal(relationLabel(tabs.getState().relations[0]!), 'Products (1)')
  assert.equal(tabs.getState().values?.['products.name'], 'Desk')
  assert.deepEqual(requests, ['/office/sellers/2/relations', '/office/sellers/2/relations?refresh=1'])
  await tabs.load()
  assert.equal(requests.at(-1), '/office/sellers/2/relations?refresh=1')
  assert.equal(relationLabel({ key: 'products', title: 'Products', url }), 'Products')
})

test('read-only relation table hides all write controls and uses only list-visible values', () => {
  const view = relationRows(page, 'ru', false)
  assert.deepEqual(view.columns.map(col => col.label), ['Название'])
  assert.deepEqual(view.rows[0]?.values, { name: 'Desk' })
  assert.deepEqual(view.rows[0]?.actions, [])
  assert.deepEqual(relationRows(page, 'ru', true).rows[0]?.actions.map(action => action.key), ['edit', 'detach'])
})

test('related record badges use the same field labels and tones as the list', () => {
  const field = { ...resource.fields[0], badges: { Desk: { label: 'Desk', labels: { ru: 'Стол' }, tone: 'info' as const } } }
  const view = relationRows({ ...page, resource: { ...resource, fields: [field] } }, 'ru', false)
  assert.deepEqual(view.rows[0]?.badges.name, { label: 'Стол', tone: 'info' })
})

test('stale page responses cannot replace search results or a new parent', async t => {
  const read = Promise.withResolvers<Response>()
  const signals: AbortSignal[] = []
  t.mock.method(globalThis, 'fetch', async (target: string, init: RequestInit) => {
    signals.push(init.signal!)
    if (target === url) return read.promise
    return Response.json(page)
  })
  const table = createRelationTable(url, () => {})
  const release = table.subscribe(() => {})
  const first = table.load()
  await table.load(url + '?filter.search=Desk')
  assert.ok(signals[0]!.aborted)
  read.resolve(Response.json({ ...page, rows: [] }))
  await first
  assert.equal(table.getState().page?.rows?.[0]?.id, '42')
  release()
  assert.ok(signals[1]!.aborted)
})

test('candidate picker keeps permitted selections across pages and posts only their exact keys', async t => {
  Object.defineProperty(globalThis, 'document', { configurable: true, value: { querySelector: () => null } })
  t.after(() => { Reflect.deleteProperty(globalThis, 'document') })
  const calls: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (target: string, init: RequestInit) => {
    if (init.method === 'POST') {
      calls.push({ target, payload: JSON.parse(String(init.body)) })
      return Response.json({ saved: true })
    }
    const id = target.endsWith('page=2') ? '002' : '001'
    return Response.json({ ...page, rows: [{ id, values: {}, canAttach: true }, { id: 'denied', values: {} }] })
  })
  let saved = 0
  const table = createRelationTable(url, () => { saved++ })
  const release = table.subscribe(() => {})
  await table.load()
  table.select('denied')
  table.select('001')
  await table.load(url + '?page=2')
  table.select('002')
  await table.attach('/attach')
  assert.deepEqual(calls, [{ target: '/attach', payload: { ids: ['001', '002'] } }])
  assert.equal(saved, 1)
  release()
})

test('filter submit and sort stay on the current relation, without changing a sibling', async t => {
  const requests: string[] = []
  t.mock.method(globalThis, 'fetch', async (target: string) => {
    requests.push(target)
    return Response.json(page)
  })
  const table = createRelationTable(url, () => {})
  const other = createRelationTable('/else', () => {})
  await table.load()
  table.filter('search', 'A & B')
  table.apply({ key: 'name', direction: 'descending' })
  assert.equal(requests.at(-1), url + '?sort=-name&filter.search=A+%26+B')
  assert.deepEqual(other.getState().filters, {})
})

test('the picker accepts up to 100 candidate IDs, then allows replacing a selection', async t => {
  const rows = Array.from({ length: 101 }, (_, i) => ({ id: String(i), values: {}, canAttach: true }))
  t.mock.method(globalThis, 'fetch', async () => Response.json({ ...page, rows }))
  const table = createRelationTable(url, () => {})
  await table.load()
  for (const row of rows) table.select(row.id)
  assert.equal(table.getState().selected.length, 100)
  assert.equal(table.getState().selected.includes('100'), false)
  table.select('1')
  table.select('100')
  assert.equal(table.getState().selected.length, 100)
  assert.equal(table.getState().selected.includes('100'), true)
})

test('leaving the parent cancels an outstanding request to open a child form', async t => {
  const pending = Promise.withResolvers<Response>()
  t.mock.method(globalThis, 'fetch', async () => pending.promise)
  const table = createRelationTable(url, () => {})
  const release = table.subscribe(() => {})
  const form = table.open(url + '/create')
  release()
  pending.resolve(Response.json({ mode: 'create', resource, submitUrl: '/create' }))
  await form
  assert.equal(table.getState().form, undefined)
})

test('a refused request removes the last visible page and exposes no stale edit controls', async t => {
  const replies = [
    Response.json({ ...page, rows: [{ id: '42', values: {}, canAttach: true }] }),
    Response.json({}, { status: 403 }),
  ]
  t.mock.method(globalThis, 'fetch', async () => replies.shift()!)
  const table = createRelationTable(url, () => {})
  await table.load()
  assert.equal(table.getState().page?.rows?.[0]?.id, '42')
  table.select('42')
  assert.deepEqual(table.getState().selected, ['42'])
  await table.load()
  assert.equal(table.getState().page, undefined)
  assert.deepEqual(table.getState().selected, [])
  assert.ok(table.getState().error)
})

test('reload recovers from a rejected filter without reopening the parent', async t => {
  const requests: string[] = []
  t.mock.method(globalThis, 'fetch', async (target: string) => {
    requests.push(target)
    return target === url ? Response.json(page) : Response.json({}, { status: 400 })
  })
  const table = createRelationTable(url, () => {})
  await table.load()
  table.filter('quantity', 'invalid')
  await table.load(url + '?filter.quantity=invalid')
  assert.ok(table.getState().error)
  assert.deepEqual(table.getState().filters, {})
  await table.load()
  assert.equal(requests.at(-1), url)
  assert.equal(table.getState().page?.rows?.[0]?.id, '42')
  assert.equal(table.getState().error, undefined)
})

test('a reloaded candidate that is no longer eligible leaves the selection', async t => {
  const replies = [
    Response.json({ ...page, rows: ['42', '43'].map(id => ({ id, values: {}, canAttach: true })) }),
    Response.json({ ...page, rows: [{ id: '42', values: {} }] }),
  ]
  t.mock.method(globalThis, 'fetch', async () => replies.shift()!)
  const table = createRelationTable(url, () => {})
  await table.load()
  table.select('42')
  table.select('43')
  await table.load()
  assert.deepEqual(table.getState().selected, ['43'])
})

test('switching away preserves the current table but ignores late responses for a nested editor', async t => {
  const pending = Promise.withResolvers<Response>()
  t.mock.method(globalThis, 'fetch', async (target: string) => target === url ? Response.json(page) : pending.promise)
  const table = createRelationTable(url, () => {})
  await table.load()
  const form = table.open('/edit')
  table.deactivate()
  pending.resolve(Response.json({ mode: 'edit', resource, submitUrl: '/edit' }))
  await form
  assert.equal(table.getState().busy, false)
  assert.equal(table.getState().form, undefined)
  assert.equal(table.getState().page?.rows?.[0]?.id, '42')
})
