import assert from 'node:assert/strict'
import test from 'node:test'

import { createListActions } from '../src/shared/list.ts'
import { showBreadcrumbs } from '../src/shared/recordDetail.ts'

test('showBreadcrumbs preserves list query on parent crumb and uses record heading on leaf', () => {
  const result = showBreadcrumbs(
    [
      { title: 'Home', url: '/office' },
      { title: 'Articles', url: '/office/articles' },
      { title: 'View record', titles: { ru: 'Просмотр' } },
    ],
    '/office/articles',
    '/office/articles?page=2&filter.search=flint',
    'First Article',
  )
  assert.deepEqual(result, [
    { title: 'Home', url: '/office' },
    { title: 'Articles', url: '/office/articles?page=2&filter.search=flint' },
    { title: 'First Article' },
  ])
})

test('createListActions calls onDeleted instead of reloading the deleted detail page', async () => {
  const prevFetch = globalThis.fetch
  const prevWindow = globalThis.window
  let reloaded = false
  const deletedLocations: string[] = []
  const router = {
    get: () => {},
    reload: () => { reloaded = true },
  }
  const fakeLocation = { href: 'http://127.0.0.1/office/articles/1/view?page=2' }
  Object.defineProperty(globalThis, 'window', { value: { location: fakeLocation }, configurable: true })
  globalThis.fetch = async () => new Response(
    JSON.stringify({ location: '/office/articles' }),
    { status: 200, headers: { 'Content-Type': 'application/json' } },
  )
  try {
    const actions = createListActions(router, {
      onDeleted: location => { deletedLocations.push(location) },
    })
    const unsubscribe = actions.subscribe(() => {})
    const props = {
      resource: { key: 'articles', title: 'Articles', url: '/office/articles', fields: [] },
      rows: [],
      page: 1,
      pageSize: 20,
      total: 1,
    }
    const row = {
      id: '1',
      revision: '1',
      values: {},
      deleteUrl: '/office/articles/1',
    }
    await actions.remove(props, row)
    unsubscribe()
  } finally {
    globalThis.fetch = prevFetch
    if (prevWindow === undefined) delete (globalThis as { window?: unknown }).window
    else Object.defineProperty(globalThis, 'window', { value: prevWindow, configurable: true })
  }
  assert.equal(reloaded, false)
  assert.deepEqual(deletedLocations, ['/office/articles'])
})
