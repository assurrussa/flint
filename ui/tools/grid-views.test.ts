import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate } from 'node:timers/promises'

import type { GridView, ListProps } from '../src/shared/contracts.ts'
import { createGridViews, gridViewPager, gridViewURL } from '../src/shared/gridViews.ts'
import { readWorkspace } from '../src/shared/workspace.ts'

const byName: GridView = { id: 'by-name', name: 'By name', sort: 'name', layout: { density: 'compact' } }
const office: GridView = { id: 'user:office', name: 'Only office', filters: { name: 'Office' } }
const list: ListProps = {
  resource: {
    key: 'categories', title: 'Categories', url: '/admin/categories', canCreate: false,
    fields: [{
      key: 'name', label: 'Name', kind: 'text', read: true, create: false, update: false,
      required: false, nullable: false, filter: true, sortable: true,
    }],
    presentation: { grid: { views: [byName] } },
  },
  page: 1, pageSize: 20, total: 0, filters: {},
}

function page(revision: string, value: { views?: GridView[], active?: string, defaultId?: string, layout?: GridView['layout'] }): ListProps {
  return { ...list, workspace: { url: '/admin/settings/workspace', entries: { 'grid:categories': { revision, value } } } }
}

test('a fresh visit restores the entire default snapshot even if its ID was already active', async t => {
  const fetch = t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) =>
    Response.json({ revision: '2', value: JSON.parse(String(init.body)).value }))
  const view: GridView = { ...office, layout: { density: 'compact', stickyHeader: true } }
  const props = page('1', { views: [view], defaultId: view.id, active: view.id, layout: { density: 'spacious' } })
  const visits: string[] = []
  const grid = createGridViews(props, url => visits.push(url))
  grid.sync(props)
  await setImmediate()
  assert.deepEqual(visits, ['/admin/categories?filter.name=Office'])
  const filtered = { ...props, filters: { name: 'Office' } }
  grid.sync(filtered)
  assert.equal(grid.getSnapshot().modified, false)
  assert.equal(grid.getSnapshot().layout.density, 'compact')
  assert.equal(grid.getSnapshot().layout.stickyHeader, true)
  const reopened = createGridViews(filtered, assert.fail)
  reopened.sync(filtered)
  await setImmediate()
  assert.equal(reopened.getSnapshot().modified, false)
  assert.equal(fetch.mock.callCount(), 1)
})

test('selecting the standard page size or original view bypasses a larger default', async t => {
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) =>
    Response.json({ revision: '2', value: JSON.parse(String(init.body)).value }))
  const view: GridView = { id: 'user:large', name: 'Large', pageSize: 50 }
  const url = list.resource.url
  const sizes = [{ size: 50, url: url + '?perPage=50' }, { size: 20, url }]
  const pager = { sizes, previous: url, links: [{ url }, { url: url + '?page=2' }] }
  const props = { ...page('1', { views: [view], defaultId: view.id, active: view.id }), pageSize: 50, gridPager: pager }
  const visits: string[] = []
  const grid = createGridViews(props, target => visits.push(target))
  const links = gridViewPager(pager, grid.getSnapshot())
  assert.equal(links.sizes?.[1].url, url + '?view=~')
  assert.equal(links.sizes?.[0].url, sizes[0].url)
  assert.equal(links.previous, url + '?view=~')
  assert.equal(links.links?.[0].url, links.previous)
  assert.equal(links.links?.[1].url, url + '?page=2')
  assert.equal(gridViewURL(props, byName), url + '?perPage=20&sort=name')
  const location = new URL(links.sizes![1].url, 'https://example.test')
  Object.defineProperty(globalThis, 'location', { configurable: true, value: location })
  t.after(() => { Reflect.deleteProperty(globalThis, 'location') })
  const standard = { ...props, pageSize: 20 }
  const resized = createGridViews(standard, assert.fail)
  resized.sync(standard)
  assert.equal(resized.getSnapshot().modified, true)
  grid.select('')
  await setImmediate()
  assert.deepEqual(visits, [url + '?view=~'])
  assert.equal(grid.getSnapshot().active, '')
  assert.equal(gridViewPager(pager, { ...grid.getSnapshot(), defaultID: '' }), pager)
})

test('autosave and overwrite retain unavailable column slots without exposing them in the grid', async t => {
  let revision = 1
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) =>
    Response.json({ revision: String(++revision), value: JSON.parse(String(init.body)).value }))
  const photo = { key: 'photo', hidden: true, width: 250 }
  const layout = { columns: [{ key: 'name' }, photo, { key: 'description' }] }
  const props = page('1', { views: [{ ...office, layout }], active: office.id, layout })
  const name = list.resource.fields[0]
  props.resource = { ...list.resource, fields: [name, { ...name, key: 'description' }] }
  const grid = createGridViews(props, assert.fail)
  grid.sync(props)
  assert.deepEqual(grid.getSnapshot().layout.columns, [{ key: 'name' }, { key: 'description' }])
  grid.update({ density: 'compact', columns: [{ key: 'description' }, { key: 'name', width: 120 }] })
  await setImmediate()
  const saved = () => readWorkspace<Parameters<typeof page>[1]>(props, 'grid:categories')
  const expected = [{ key: 'description' }, photo, { key: 'name', width: 120 }]
  assert.deepEqual(saved()?.layout?.columns, expected)
  assert.deepEqual(grid.getSnapshot().layout.columns, [expected[0], expected[2]])
  grid.overwrite(office.id)
  await setImmediate()
  assert.deepEqual(saved()?.views?.[0].layout?.columns, expected)
  grid.sync({ ...props, resource: { ...props.resource, fields: [...props.resource.fields, { ...name, key: 'photo' }] } })
  assert.deepEqual(grid.getSnapshot().layout.columns, expected)
  grid.reset()
  await setImmediate()
  assert.equal(saved()?.layout, undefined)
  assert.equal(saved()?.active, '')
  assert.deepEqual(grid.getSnapshot().layout.columns, [{ key: 'name' }, { key: 'description' }, { key: 'photo' }])
})

test('a workspace refresh after a conflict preserves the other tab’s view on the next save', async t => {
  const views = [office, { id: 'user:other', name: 'Other tab', filters: { name: 'Other' } }]
  const writes: Array<{ revision: string, value: { views: GridView[], layout: { density: string } } }> = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    const body = JSON.parse(String(init.body))
    writes.push(body)
    return writes.length === 1
      ? Response.json({ revision: '2', value: { views } }, { status: 409 })
      : Response.json({ revision: '3', value: body.value })
  })
  const initial = page('1', { views: [office] })
  const grid = createGridViews(initial, assert.fail)
  grid.sync(initial)
  grid.update({ density: 'compact' })
  await setImmediate()
  assert.ok(grid.getSnapshot().error)
  assert.equal(writes.length, 1)
  assert.equal(writes[0].revision, '1')

  grid.sync(page('2', { views }))
  grid.update({ density: 'spacious' })
  await setImmediate()
  assert.equal(grid.getSnapshot().error, '')
  assert.equal(writes.length, 2)
  assert.equal(writes[1].revision, '2')
  assert.deepEqual(writes[1].value.views, views)
  assert.equal(writes[1].value.layout.density, 'spacious')
})

test('without Workspace an Inertia refresh does not reapply the URL view after Reset layout', t => {
  const location = new URL('https://example.test/admin/categories?view=by-name&sort=name')
  Object.defineProperty(globalThis, 'location', { configurable: true, value: location })
  t.after(() => { Reflect.deleteProperty(globalThis, 'location') })
  const props: ListProps = { ...list, sort: { key: 'name', direction: 'ascending' } }
  const grid = createGridViews(props, assert.fail)
  grid.sync(props)
  assert.equal(grid.getSnapshot().active, byName.id)
  assert.equal(grid.getSnapshot().layout.density, 'compact')
  grid.reset()
  grid.sync({ ...props })
  assert.equal(grid.getSnapshot().active, '')
  assert.equal(grid.getSnapshot().layout.density, undefined)
})

test('a clean URL marks an active filtered view as modified and allows reapplying the saved filter', async t => {
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) =>
    Response.json({ revision: '2', value: JSON.parse(String(init.body)).value }))
  const props = page('1', { active: office.id, views: [office] })
  const visits: string[] = []
  const grid = createGridViews(props, url => visits.push(url))
  grid.sync(props)
  assert.equal(grid.getSnapshot().active, office.id)
  assert.equal(grid.getSnapshot().modified, true)
  assert.deepEqual(visits, [])
  grid.select(office.id)
  await setImmediate()
  assert.equal(visits.length, 1)
  const target = new URL(visits[0], 'https://example.test')
  assert.equal(target.pathname, props.resource.url)
  assert.equal(target.searchParams.get('filter.name'), 'Office')
  grid.sync({ ...props, filters: { name: 'Office' } })
  assert.equal(grid.getSnapshot().modified, false)
})

test('opening a record from search takes precedence over the default view’s sort', async t => {
  const fetch = t.mock.method(globalThis, 'fetch', async () => Response.json({ revision: '2' }))
  const props = page('1', { defaultId: byName.id })
  const focused = { ...props, openRecord: { id: '7', values: { name: 'Office' } } }
  const visits: string[] = []
  const grid = createGridViews(focused, url => visits.push(url))
  grid.sync(focused)
  await setImmediate()
  assert.deepEqual(visits, [])
  assert.equal(fetch.mock.callCount(), 0)
})
