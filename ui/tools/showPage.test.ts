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

test('createListActions reloads single-record ShowPage props without list pagination', async () => {
  const prevFetch = globalThis.fetch
  const prevWindow = globalThis.window
  let reloaded = false
  const router = {
    get: () => {},
    reload: (options?: {
      onBeforeUpdate?: () => void
      onSuccess?: (page: { props: Record<string, unknown>; flash?: Record<string, unknown> }) => void
      onFinish?: () => void
    }) => {
      reloaded = true
      options?.onBeforeUpdate?.()
      options?.onSuccess?.({
        props: {
          resource: { key: 'articles', title: 'Articles', url: '/office/articles', fields: [] },
          record: { id: '1', revision: '2', values: { name: 'Published' } },
        },
        flash: {},
      })
      options?.onFinish?.()
    },
  }
  const fakeLocation = { href: 'http://127.0.0.1/office/articles/1/view?page=2' }
  Object.defineProperty(globalThis, 'window', { value: { location: fakeLocation }, configurable: true })
  globalThis.fetch = async () => new Response(
    JSON.stringify({ location: '/office/articles' }),
    { status: 200, headers: { 'Content-Type': 'application/json' } },
  )
  let finalState: { error: boolean; needsRefresh: boolean; message: string } | undefined
  try {
    const actions = createListActions(router)
    const unsubscribe = actions.subscribe(() => { finalState = actions.getState() })
    const props = {
      resource: { key: 'articles', title: 'Articles', url: '/office/articles', fields: [] },
      rows: [{ id: '1', revision: '1', values: { name: 'Draft' } }],
      page: 1,
      pageSize: 1,
      total: 1,
    }
    const row = {
      id: '1',
      revision: '1',
      values: { name: 'Draft' },
      rowActions: [{ url: '/office/articles/1/actions/publish', label: 'Publish' }],
    }
    await actions.runAction(props, row, { url: '/office/articles/1/actions/publish', label: 'Publish' })
    unsubscribe()
  } finally {
    globalThis.fetch = prevFetch
    if (prevWindow === undefined) delete (globalThis as { window?: unknown }).window
    else Object.defineProperty(globalThis, 'window', { value: prevWindow, configurable: true })
  }
  assert.equal(reloaded, true)
  assert.equal(finalState?.error, false)
  assert.equal(finalState?.needsRefresh, false)
  assert.equal(finalState?.message, '')
})
