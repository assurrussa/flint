import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate } from 'node:timers/promises'

import type { GridView, ListProps } from '../src/shared/contracts.ts'
import { galleryLayout, saveGalleryLayout } from '../src/shared/gallery.ts'
import { gridViewPicker } from '../src/shared/gridControls.ts'
import { readGridWorkspace, saveGridWorkspace, createGridViews, gridViewPager, gridViewURL, resourceListPager } from '../src/shared/gridViews.ts'
import { ensureLocale, translate } from '../src/shared/locale.ts'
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

test('the saved view title follows the full, localized option including default and modified states', async () => {
  await ensureLocale('ru')
  const view = { id: office.id, name: 'Office '.repeat(11).trim(), personal: true }
  const initial = { views: [view], active: '', defaultID: '', modified: false }
  const original = gridViewPicker(initial, message => message)
  assert.equal(original.value, '')
  assert.equal(original.title, 'Original view ★')

  const ru = (message: string) => translate('ru', message)
  const saved = { ...initial, active: view.id, defaultID: view.id }
  const current = gridViewPicker(saved, ru)
  assert.equal(current.title, view.name + ' ★')
  assert.equal(current.options[0].label, 'Исходный вид')
  assert.equal(current.active?.name, view.name)

  const modified = gridViewPicker({ ...saved, modified: true }, ru)
  assert.equal(modified.value, '~')
  assert.equal(modified.title, view.name + ' · Вид изменён')
  assert.deepEqual(modified.options[0], { id: '~', label: modified.title, disabled: true })
  assert.deepEqual(modified.options.slice(1), current.options)
})

test('switching account ignores old revisions, queued changes and late navigation during a new save', async t => {
  const old = page('5', { views: [office], layout: { density: 'compact' } })
  const next = page('1', { views: [], layout: { density: 'spacious' } })
  old.workspace!.scope = 'first'
  next.workspace!.scope = 'second'
  const first = Promise.withResolvers<Response>()
  const second = Promise.withResolvers<Response>()
  const writes: Array<{ revision: string, value: { views: GridView[] } }> = []
  t.mock.method(globalThis, 'fetch', (_url: string, init: RequestInit) => {
    writes.push(JSON.parse(String(init.body)))
    return writes.length === 1 ? first.promise : second.promise
  })
  const grid = createGridViews(old, assert.fail)
  grid.sync(old)
  grid.select(office.id)
  grid.update({ density: 'compact' })
  grid.sync(next)
  assert.equal(grid.getSnapshot().layout.density, 'spacious')
  assert.equal(grid.getSnapshot().views.some(view => view.personal), false)
  assert.equal(grid.getSnapshot().busy, false)
  grid.update({ density: 'standard' })
  first.resolve(Response.json({ revision: '6', value: writes[0].value }))
  await setImmediate()
  assert.equal(grid.getSnapshot().busy, true)
  assert.equal(grid.getSnapshot().layout.density, 'standard')
  assert.deepEqual(writes.map(write => write.revision), ['5', '1'])
  assert.deepEqual(writes[1].value.views, [])
  second.resolve(Response.json({ revision: '2', value: writes[1].value }))
  await setImmediate()
  assert.equal(grid.getSnapshot().busy, false)
  assert.equal(grid.getSnapshot().error, '')
})

test('changing the settings URL, disabling or disposing a grid drops pending writes and late failures', async t => {
  const changed = page('1', { layout: { density: 'standard' } })
  changed.workspace!.url = '/other/settings/workspace'
  for (const next of [changed, list, undefined]) {
    const initial = page('5', { views: [office] })
    const response = Promise.withResolvers<Response>()
    const fetch = t.mock.method(globalThis, 'fetch', () => response.promise)
    const grid = createGridViews(initial, assert.fail)
    grid.sync(initial)
    grid.select(office.id)
    grid.update({ density: 'compact' })
    if (next) grid.sync(next)
    else grid.dispose()
    response.resolve(Response.json({}, { status: 500 }))
    await setImmediate()
    assert.equal(fetch.mock.callCount(), 1)
    assert.equal(grid.getSnapshot().error, '')
    if (next) {
      assert.equal(grid.getSnapshot().views.some(view => view.personal), false)
      assert.equal(grid.getSnapshot().layout.density, next.workspace ? 'standard' : undefined)
      assert.equal(grid.getSnapshot().canSave, !!next.workspace)
    }
    fetch.mock.restore()
  }
})

test('a rejected deletion is rolled back before the next layout autosave', async t => {
  const props = page('1', { views: [office], active: office.id, defaultId: office.id })
  const writes: Array<{ revision: string, value: Parameters<typeof page>[1] }> = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    const body = JSON.parse(String(init.body))
    writes.push(body)
    return writes.length === 1
      ? Response.json({}, { status: 500 })
      : Response.json({ revision: '2', value: body.value })
  })
  const grid = createGridViews(props, assert.fail)
  grid.remove(office.id)
  await setImmediate()
  assert.ok(grid.getSnapshot().error)
  assert.equal(grid.getSnapshot().active, office.id)
  assert.equal(grid.getSnapshot().defaultID, office.id)
  grid.update({ density: 'compact' })
  await setImmediate()
  assert.deepEqual(writes.map(write => write.revision), ['1', '1'])
  assert.deepEqual(writes[0].value.views, [])
  assert.deepEqual(writes[1].value.views, [office])
  assert.equal(writes[1].value.layout?.density, 'compact')
  assert.equal(grid.getSnapshot().error, '')
})

test('when a queued save fails, the previous confirmed change remains the basis for retry', async t => {
  const props = page('1', { views: [office], active: office.id })
  const writes: Array<{ revision: string, value: Parameters<typeof page>[1] }> = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    const body = JSON.parse(String(init.body))
    writes.push(body)
    return writes.length === 2
      ? Response.json({}, { status: 500 })
      : Response.json({ revision: String(Number(body.revision) + 1), value: body.value })
  })
  const grid = createGridViews(props, assert.fail)
  grid.rename(office.id, 'Renamed')
  grid.remove(office.id)
  await setImmediate()
  assert.ok(grid.getSnapshot().error)
  assert.equal(grid.getSnapshot().views.find(v => v.id === office.id)?.name, 'Renamed')
  grid.update({ density: 'spacious' })
  await setImmediate()
  assert.deepEqual(writes.map(write => write.revision), ['1', '2', '2'])
  assert.deepEqual(writes[2].value.views, [{ ...office, name: 'Renamed' }])
})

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

test('an empty numbered page offers one server recovery target even if Previous is still out of range', () => {
  const state = createGridViews(list, assert.fail).getSnapshot()
  const base = '/panel/categories?filter.search=A%2BB&perPage=20&sort=-name&view=by-name'
  const refresh = base + '&page=3'
  const sizes = [{ size: 20, url: base }]
  const pager = { refresh, sizes, previous: base + '&page=98', links: [{ label: '3', url: refresh }] }
  assert.deepEqual(resourceListPager({ ...list, gridPager: pager, page: 99 }, state), { previous: refresh, sizes })
  assert.equal(pager.previous, base + '&page=98')
  assert.deepEqual(resourceListPager({ ...list, gridPager: { refresh, sizes }, gridScroll: { data: [] } }, state), { previous: refresh, sizes })
  const ordinary = { previous: base, sizes, links: pager.links }
  assert.equal(resourceListPager({ ...list, gridPager: ordinary }, state), ordinary)
})

test('distant simple pages also have a direct way back to the first filtered page', () => {
  const state = createGridViews(list, assert.fail).getSnapshot()
  const first = list.resource.url + '?filter.name=A%2BB'
  const refresh = first + '&page=998'
  const distant = { ...list, page: 999, total: -1, filters: { name: 'A+B' }, gridPager: { refresh } }
  const pager = resourceListPager(distant, state)!
  assert.equal(pager.first, first)
  assert.equal(pager.previous, refresh)
  assert.equal(resourceListPager({ ...distant, page: 2, gridPager: { refresh: first } }, state)?.first, undefined)
})

test('page and cursor recovery respect a cleared default view and skip restart for accumulated rows', () => {
  const state = createGridViews(page('1', { views: [office], defaultId: office.id }), assert.fail).getSnapshot()
  const refresh = list.resource.url
  const sizes = [{ size: 20, url: refresh }]
  const target = refresh + '?view=~'
  const numbered = resourceListPager({ ...list, gridPager: { refresh, sizes } }, state)!
  assert.equal(numbered.previous, target)
  assert.equal(numbered.sizes?.[0].url, target)
  const cursor = { refresh, first: refresh, sizes }
  const restarted = resourceListPager({ ...list, total: -1, gridPager: cursor }, state)!
  assert.equal(restarted.first, target)
  assert.equal(restarted.previous, undefined)
  const accumulated = resourceListPager({ ...list, gridPager: cursor, gridScroll: { data: [{ id: '1', values: {} }] } }, state)!
  assert.equal(accumulated.first, undefined)
  assert.equal(accumulated.previous, undefined)
  assert.equal(accumulated.sizes?.[0].url, target)
  assert.equal(cursor.first, refresh)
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

test('standalone workspace keeps the confirmed layout on a conflicting write', async t => {
  const props = page('3', { views: [office] })
  let revision = '0'
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    const sent = JSON.parse(String(init.body))
    assert.equal(sent.key, 'grid:stock')
    assert.equal(sent.revision, revision)
    if (revision !== '0') return Response.json({}, { status: 409 })
    revision = '1'
    return Response.json({ revision, value: sent.value })
  })
  assert.equal(readGridWorkspace(props, 'stock'), undefined)
  await saveGridWorkspace(props, 'stock', { layout: { density: 'compact' } })
  await assert.rejects(saveGridWorkspace(props, 'stock', { layout: {} }))
  assert.equal(readGridWorkspace(props, 'stock')?.layout?.density, 'compact')
  assert.deepEqual(readGridWorkspace(props, 'categories')?.views, [office])
})

test('a standalone grid can edit nested preferences without mutating the confirmed page or cache', async t => {
  const props = page('4', { views: [office], layout: { columns: [{ key: 'name', width: 100 }] } })
  const writes: Array<{ revision: string, value: Parameters<typeof page>[1] }> = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    const body = JSON.parse(String(init.body))
    writes.push(body)
    return writes.length === 1 ? Response.json({ revision: '5', value: body.value }) : Response.json({}, { status: 409 })
  })
  const draft = readGridWorkspace(props, 'categories')!
  draft.layout!.columns![0].width = 170
  draft.views![0].filters!.name = 'Home'
  assert.equal(readGridWorkspace(props, 'categories')!.layout!.columns![0].width, 100)
  assert.equal(office.filters!.name, 'Office')
  await saveGridWorkspace(props, 'categories', draft)
  const next = readGridWorkspace(props, 'categories')!
  next.views![0].filters!.name = 'Remote'
  await assert.rejects(saveGridWorkspace(props, 'categories', next))
  assert.deepEqual(writes.map(write => write.revision), ['4', '5'])
  assert.equal(readGridWorkspace(props, 'categories')!.views![0].filters!.name, 'Home')
})

test('a standalone gallery draft cannot borrow a fresh revision or cross workspace scopes', async t => {
  const initial = { ...page('1', { layout: { density: 'compact' } }), galleryGridKey: 'categories' }
  const fresh = { ...page('2', { layout: { density: 'spacious' } }), galleryGridKey: 'categories' }
  const clean = galleryLayout(initial)
  const draft = { ...clean, dirty: true, layout: { stickyHeader: true } }
  assert.equal(galleryLayout(fresh, clean).layout.density, 'spacious')
  const retained = galleryLayout(fresh, draft)
  assert.equal(retained, draft)
  const writes: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    writes.push(JSON.parse(String(init.body)).revision)
    return Response.json({}, { status: 409 })
  })
  assert.equal(await saveGalleryLayout(retained, message => message), false)
  assert.deepEqual(writes, ['1'])
  for (const props of [
    { ...fresh, workspace: { ...fresh.workspace!, scope: 'second' } },
    { ...fresh, workspace: { ...fresh.workspace!, url: '/other/workspace' } },
    { ...fresh, galleryGridKey: 'other' },
    { ...fresh, workspace: undefined },
  ]) {
    const switched = galleryLayout(props, draft)
    assert.equal(switched.dirty, false)
    assert.equal(switched.layout.stickyHeader, undefined)
  }
})

test('narrow mode stays page-local without Workspace and rolls back to the confirmed preference on conflict', async t => {
  const local = createGridViews(list, () => assert.fail('narrow mode must not navigate'))
  local.setNarrowMode('summary')
  assert.equal(local.getSnapshot().narrowMode, 'summary')
  assert.equal(createGridViews(list, () => {}).getSnapshot().narrowMode, 'table')
  const props = page('1', { views: [office], active: office.id })
  const grid = createGridViews(props, () => assert.fail('narrow mode must not navigate'))
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    const { value, revision } = JSON.parse(String(init.body))
    assert.equal(value.active, office.id)
    assert.deepEqual(value.views, [office])
    return revision === '1' ? Response.json({ revision: '2', value }) : Response.json({}, { status: 409 })
  })
  grid.setNarrowMode('summary')
  await setImmediate()
  assert.equal(createGridViews(props, () => {}).getSnapshot().narrowMode, 'summary')
  grid.setNarrowMode('table')
  await setImmediate()
  assert.ok(grid.getSnapshot().error)
  assert.equal(grid.getSnapshot().narrowMode, 'summary')
})
