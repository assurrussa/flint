import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { ListProps, ListRecord } from '../src/shared/contracts.ts'
import { createListActions, pageURL, selectableRows } from '../src/shared/list.ts'

const props: ListProps = {
  resource: { key: 'categories', title: 'Categories', fields: [], url: '/admin/categories', canCreate: false },
  filters: { name: 'Office supplies' }, page: 3, pageSize: 20, total: 41,
}
const row: ListRecord = { id: '41', deleteUrl: '/admin/categories/41', revision: '3', values: { name: 'Office supplies' } }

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
