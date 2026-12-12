import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { ListProps, ListRecord } from '../src/shared/contracts.ts'
import { createListActions, formQuerySuffix, pageURL, recordChanges, rowActionGroups, selectableRows } from '../src/shared/list.ts'
import { recordDetailProps } from '../src/shared/recordDetail.ts'

const props: ListProps = {
  resource: { key: 'categories', title: 'Categories', fields: [], url: '/admin/categories', canCreate: false },
  filters: { name: 'Office supplies' }, page: 3, pageSize: 20, total: 41,
}
const row: ListRecord = { id: '41', deleteUrl: '/admin/categories/41', revision: '3', values: { name: 'Office supplies' } }

test('stock form links use the server query and the visible position for infinite lists', () => {
  const query = 'filter.name=Office+supplies&perPage=20&sort=-name'
  const formQuery = query + '&page=4'
  assert.equal(formQuerySuffix({}, '?page=3'), '')
  assert.equal(formQuerySuffix({ formQuery }, '?page=3'), '?' + formQuery)
  const gridScroll = { data: [row] }
  const canonical = 'cursor=a%2Fb%3D&filter.name=~%2A&sort=name'
  assert.equal(formQuerySuffix({ formQuery: canonical, gridScroll }, '?cursor=a%2Fb%3D'), '?' + canonical)
  assert.equal(formQuerySuffix({ formQuery, gridScroll }, '?page=2&filter.name=other&extra=value'), '?filter.name=Office+supplies&page=2&perPage=20&sort=-name')
  assert.equal(formQuerySuffix({ formQuery, gridScroll }, '?cursor=a%2Fb%3D'), '?cursor=a%2Fb%3D&' + query)
  assert.equal(formQuerySuffix({ formQuery: 'cursor=next', gridScroll }, ''), '')
})

function mockBrowser(t: TestContext, status: number, body: object) {
  const globals = { document: { querySelector: () => null }, window: { location: { href: 'https://app.test/admin/categories?page=3' } } }
  for (const [name, value] of Object.entries(globals)) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => {
      if (previous) Object.defineProperty(globalThis, name, previous)
      else Reflect.deleteProperty(globalThis, name)
    })
  }
  const requests: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (_: string, init: RequestInit) => {
    requests.push(JSON.parse(String(init.body)))
    return Response.json(body, { status })
  })
  return requests
}

function mockRouter(total: number, fail = false) {
  const visits: unknown[] = []
  type VisitOptions = {
    onBeforeUpdate?: (page: object) => void
    onSuccess: (page: object) => void
    onFinish: () => void
  }
  function accept(options: VisitOptions, page: object) {
    options.onBeforeUpdate?.(page)
    options.onSuccess(page)
  }
  const router = {
    reload(options: VisitOptions) {
      visits.push('reload')
      if (!fail) accept(options, { props: { page: 3, pageSize: 20, total, gridPager: total === 40 ? { refresh: '/admin/categories?filter.name=Office+supplies&page=2' } : undefined } })
      options.onFinish()
    },
    get(url: string, _: object, options: VisitOptions & { replace: boolean }) {
      visits.push({ url, replace: options.replace })
      accept(options, { props: { page: 2 } })
      options.onFinish()
    },
  } as unknown as Parameters<typeof createListActions>[0]
  return { router, visits }
}

test('row actions use server capabilities and show validation errors without changing pages', async t => {
  const requests = mockBrowser(t, 422, { errors: { name: 'Supply a review title.' } })
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const action = { label: 'Approve', url: '/office/categories/41/actions/approve' }
  await actions.runAction(props, row, action)
  assert.equal(requests.length, 0)
  await actions.runAction(props, { ...row, rowActions: [action] }, action)
  assert.deepEqual(requests, [{ revision: '3' }])
  assert.deepEqual(visits, [])
  assert.equal(actions.getState().message, 'Supply a review title.')
})

test('a no-op row action never claims a write if refreshing the list fails', async t => {
  mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(41, true)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const action = { label: 'Approve', url: '/office/categories/41/actions/approve' }
  await actions.runAction(props, { ...row, rowActions: [action] }, action)
  assert.deepEqual(visits, ['reload'])
  assert.equal(actions.getState().needsRefresh, true)
  assert.equal(actions.getState().message, 'Could not refresh the list.')
})

test('detail slots receive visible fields independently from index visibility', () => {
  const field = { kind: 'text', label: 'Name', read: true, create: false, update: false, required: false, nullable: false, filter: false }
  const data = recordDetailProps({ ...row, values: { ...row.values, count: 8, note: 'internal' } }, [
    { ...field, key: 'name', hideOnIndex: true },
    { ...field, key: 'count', hideOnDetail: true },
    { ...field, key: 'note', read: false },
  ])
  assert.deepEqual(data, { id: row.id, values: { name: row.values.name } })
  const resource = { ...props.resource, fields: [{ ...field, key: 'name', hideOnIndex: true }] }
  const conflict = { before: row, current: { ...row, values: { name: 'Detail only' } } }
  assert.deepEqual(recordChanges(resource, conflict), [])
})

test('deleting the last row of a page keeps filters on the new last page', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(40)
  const actions = createListActions(router)
  const unsubscribe = actions.subscribe(() => {})
  t.after(unsubscribe)

  await actions.remove(props, row)

  assert.deepEqual(requests, [{ revision: '3' }])
  assert.deepEqual(visits, ['reload', { url: '/admin/categories?filter.name=Office+supplies&page=2', replace: true }])
  assert.equal(actions.getState().needsRefresh, false)
  assert.equal(actions.getState().error, false)
})

test('a confirmed delete remains successful when refreshing the table fails', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(40, true)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))

  await actions.remove(props, row)

  assert.deepEqual(visits, ['reload'])
  assert.equal(actions.getState().needsRefresh, true)
  assert.equal(actions.getState().message, 'Record deleted. Could not refresh the list.')
  await actions.remove(props, row)
  assert.equal(requests.length, 1)
})

test('an unconfirmed delete blocks repeated writes until a successful refresh', async t => {
  const requests = mockBrowser(t, 500, {})
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  const unsubscribe = actions.subscribe(() => {})
  t.after(unsubscribe)

  await actions.remove(props, row)
  assert.equal(actions.getState().needsRefresh, true)
  await actions.remove(props, row)
  assert.equal(requests.length, 1)
  assert.deepEqual(visits, [])

  await actions.refresh(props)
  assert.equal(actions.getState().needsRefresh, false)
  assert.deepEqual(visits, ['reload'])
})

test('resource navigation keeps the selected order with or without filters', () => {
  const sort = { key: 'name', direction: 'descending' } as const
  assert.equal(pageURL({ ...props, sort }), '/admin/categories?sort=-name&filter.name=Office+supplies')
  assert.equal(pageURL({ resource: props.resource, sort }), '/admin/categories?sort=-name')
  assert.equal(pageURL({ resource: props.resource }), '/admin/categories')
})

test('bulk restore uses only explicit row IDs and versions and refreshes the trash page', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const trashed = { ...row, restoreUrl: '/admin/categories/41/restore' }
  const page = { ...props, bulkRestoreUrl: '/admin/categories/bulk-restore', rows: [trashed, row] }

  assert.deepEqual(selectableRows({ rows: page.rows }), [])
  assert.deepEqual(selectableRows(page), [trashed])
  await actions.restoreSelected(page, selectableRows(page))

  assert.deepEqual(requests, [{ records: [{ id: '41', revision: '3' }] }])
  assert.deepEqual(visits, ['reload'])
  assert.equal(actions.getState().needsRefresh, false)
})

test('bulk update sends only selected editable row IDs and revisions', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const action = { url: '/admin/categories/bulk-update/activate', label: 'Activate selected' }
  const activePage = { ...props, bulkUpdates: [action], rows: [
    { ...row, editUrl: '/admin/categories/41/edit' }, { ...row, id: '42' },
  ] }

  const selected = selectableRows(activePage)
  assert.deepEqual(selected.map(item => item.id), ['41'])
  await actions.updateSelected(activePage, action, selected)
  assert.deepEqual(requests, [{ records: [{ id: '41', revision: '3' }] }])
  assert.deepEqual(visits, ['reload'])
})

test('row action placement keeps legacy defaults and never exposes missing row actions', () => {
  const resource = { ...props.resource, compactActions: true }
  const editable = { ...row, editUrl: '/admin/categories/41/edit' }
  assert.deepEqual(rowActionGroups(resource, editable, true), [
    { overflow: false, actions: ['view', 'edit'] },
    { overflow: true, actions: ['delete'] },
  ])
  assert.deepEqual(rowActionGroups({ ...resource, overflowActions: [] }, editable, true),
    [{ overflow: false, actions: ['view', 'edit', 'delete'] }])
  const custom = { ...resource, overflowActions: ['view', 'edit', 'restore'] as const }
  const options = { ...custom, overflowActions: [...custom.overflowActions] }
  assert.deepEqual(rowActionGroups(options, editable, true), [
    { overflow: false, actions: ['delete'] },
    { overflow: true, actions: ['view', 'edit'] },
  ])
  assert.deepEqual(rowActionGroups(options, row, false), [{ overflow: false, actions: ['delete'] }])
})
