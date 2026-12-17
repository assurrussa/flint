import assert from 'node:assert/strict'
import test from 'node:test'

import type { ListProps } from '../src/shared/contracts.ts'
import { createListExport, exportChecks, exportColumnPreview, exportDraft, exportScope, keepListExport, moveExportColumn, resumeListExport, tableExportFields } from '../src/shared/listExport.ts'

const props: ListProps = {
  resource: { key: 'orders', title: 'Orders', fields: [], url: '/admin/orders', canCreate: false },
  page: 1, pageSize: 25, total: 75, filters: { status: 'draft', search: 'new' },
  exportUrl: '/admin/orders/export?filter.status=draft&filter.search=new', exportFormats: ['csv', 'xlsx'],
  exportFields: ['id', 'status', 'total'], exportMaxSelected: 500, exportContext: 'scope1',
}

test('column preview preserves the selected order and limits long lists', () => {
  const labels = new Map([['id', 'ID'], ['status', 'State'], ['extra', 'Excluded']])
  assert.equal(exportColumnPreview(['status', 'id'], labels), 'State, ID')
  assert.equal(exportColumnPreview(['id', 'total', 'status', 'client', 'city'], labels), 'ID, total, State, client, …')
  assert.equal(exportColumnPreview([], labels), '')
})

test('export follows list scope and applied filters across sorting, sizing and paging', () => {
  const scope = exportScope(props)
  assert.equal(exportScope({ ...props, page: 2, pageSize: 50, sort: { key: 'id', direction: 'descending' },
    exportUrl: props.exportUrl + '&sort=-id', filters: { search: 'new', status: 'draft' } }), scope)
  for (const change of [
    { filters: { ...props.filters, search: 'old' } },
    { filters: { ...props.filters, deleted: 'true' } },
    { resource: { ...props.resource, key: 'products' } },
    { exportContext: 'scope2' },
    { exportFields: ['id'] },
    { exportUrl: undefined },
  ]) assert.notEqual(exportScope({ ...props, ...change }), scope)
})

test('remounting can resume only the current list visit in the same router', () => {
  const events = new EventTarget()
  const router = {
    on(name: string, listener: EventListener) {
      events.addEventListener(name, listener)
      return () => events.removeEventListener(name, listener)
    },
  } as unknown as Parameters<typeof keepListExport>[0]
  const emit = (name: string, component: string) =>
    events.dispatchEvent(new CustomEvent(name, { detail: { page: { component } } }))
  const exporter = createListExport()
  exporter.start()
  exporter.toggle(['1'], true, 500)
  exporter.apply(['total'])
  for (const event of ['navigate', 'success']) {
    keepListExport(router, 'orders', exporter)
    emit(event, 'Flint/Resources/Index')
    const active = resumeListExport(router, 'orders').getState()
    assert.deepEqual(active.ids, new Set(['1']))
    assert.deepEqual(active.fields, ['total'])
    assert.equal(resumeListExport({ ...router }, 'orders').getState().ids, undefined)
    assert.equal(resumeListExport(router, 'different').getState().ids, undefined)
    emit(event, 'Flint/Dashboard')
    assert.equal(resumeListExport(router, 'orders').getState().ids, undefined)
  }
  keepListExport(router, 'orders', exporter)
  keepListExport(router, undefined, createListExport())
  assert.equal(resumeListExport(router, 'orders').getState().ids, undefined)
})

test('Load More keeps one scope until a batch has a different or missing export context', async t => {
  const row = { id: 'A-1', values: {}, exportContext: props.exportContext }
  const scope = exportScope(props)
  assert.ok(scope)
  assert.equal(exportScope({ ...props, rows: [{ ...row, exportContext: undefined }] }), scope)
  const loaded = Array.from({ length: 75 }, (_, index) => ({ ...row, id: String(index) }))
  assert.equal(exportScope({ ...props, gridScroll: { data: loaded } }), scope)
  const exporter = createListExport()
  exporter.start()
  exporter.toggle(['1'], true, 500)
  const fetch = t.mock.method(globalThis, 'fetch', () => Response.error())
  for (const exportContext of ['scope2', undefined]) {
    const changed = { ...props, gridScroll: { data: [...loaded, { ...row, exportContext }] } }
    assert.equal(exportScope(changed), undefined)
    await exporter.download(changed, 'csv')
  }
  assert.equal(fetch.mock.callCount(), 0)
})

test('export selects unversioned rows across pages and rejects a whole over-limit batch', () => {
  const page = { ...props, rows: [{ id: 'A-1', values: {} }, { id: '9007199254740993', values: {} }] }
  const more = { ...props, gridScroll: { data: ['B-2', 'C-3'].map(id => ({ id, values: {}, exportContext: props.exportContext })) } }
  const exporter = createListExport()
  const read = exporter.getState
  assert.equal(exportChecks(page, read().ids, [], []).page.size, 0)
  exporter.start()
  const checks = () => exportChecks(page, read().ids, [], [])
  assert.equal(exporter.toggle(checks().page, true, 3), true)
  assert.equal(checks().all, true)
  assert.equal(exporter.toggle(exportChecks(more, read().ids, [], []).page, true, 3), false)
  assert.match(read().message!, /up to 3 records/)
  assert.deepEqual([...read().ids!], ['A-1', '9007199254740993'])
  exporter.toggle(['B-2'], true, 3)
  assert.equal(exportChecks(more, read().ids, [], []).some, true)
  exporter.toggle(checks().page, false, 3)
  assert.deepEqual([...read().ids!], ['B-2'])
  exporter.apply(['total'])
  exporter.clear()
  assert.equal(read().ids?.size, 0)
  exporter.exit()
  assert.equal(read().ids, undefined)
  assert.deepEqual(read().fields, ['total'])
  exporter.reset()
  assert.equal(read().fields, undefined)
})

test('table projection intersects visible columns after applying grid pins, without an implicit fallback', () => {
  const columns = ['id', 'seller', 'status', 'total'].map(key => ({ key, label: key }))
  const keys = props.exportFields!
  assert.deepEqual(tableExportFields(keys, columns, { columns: [
    { key: 'total', pin: 'left' }, { key: 'status', hidden: true },
  ] }), ['total', 'id'])
  const empty = tableExportFields(keys, columns, { columns: keys.map(key => ({ key, hidden: true })) })
  assert.deepEqual(empty, [])
  assert.equal(exportDraft(keys, empty).some(item => item.checked), false)
  const draft = exportDraft(keys, ['total', 'status'])
  const moved = moveExportColumn(draft, 1, -1)
  assert.deepEqual(moved.filter(item => item.checked).map(item => item.key), ['status', 'total'])
  assert.equal(draft[0].key, 'total')
})

test('selected export has one in-flight request, retains exact IDs on a refusal and ignores stale responses', async t => {
  const exporter = createListExport()
  const read = exporter.getState
  const replies = [Promise.withResolvers<Response>(), Promise.withResolvers<Response>()]
  const requests: RequestInit[] = []
  t.mock.method(globalThis, 'fetch', (url: string, init: RequestInit) => {
    assert.equal(url, props.exportUrl)
    return replies[requests.push(init) - 1].promise
  })
  exporter.start()
  await exporter.download(props, 'csv')
  assert.equal(requests.length, 0)
  exporter.toggle(['A-1', 'B-2'], true, 500)
  exporter.apply(['total', 'status'])
  const first = exporter.download(props, 'csv')
  await exporter.download(props, 'xlsx')
  assert.equal(requests.length, 1)
  assert.deepEqual(Object.fromEntries(requests[0].body as URLSearchParams), {
    ids: '["A-1","B-2"]', fields: '["total","status"]', mode: 'selected', exportContext: 'scope1', format: 'csv',
  })
  assert.equal(read().busy, true)
  exporter.cancel()
  assert.equal(requests[0].signal?.aborted, true)
  const second = exporter.download(props, 'xlsx')
  replies[0].resolve(new Response('<html>login</html>'))
  await first
  assert.equal(read().busy, true)
  assert.equal(read().message, undefined)
  replies[1].resolve(Response.json({ notification: { type: 'warning', title: 'Export', message: 'Refresh your selection.' } }, { status: 409 }))
  await second
  assert.equal(read().message, 'Refresh your selection.')
  assert.equal(read().busy, false)
  assert.deepEqual([...read().ids!], ['A-1', 'B-2'])
})
