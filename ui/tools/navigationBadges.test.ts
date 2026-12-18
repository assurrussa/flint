import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import type { ReloadOptions, Router } from '@inertiajs/core'
import { groupedNavigation, headerGroups, localizedHeaderLinks, sidebarLink, sidebarStorageKey, saveSidebar, sidebarClosed } from '../src/shared/navigation.ts'
import { installNavigationBadges, refreshNavigationBadges } from '../src/shared/navigationBadges.ts'
import { registerMessages } from '../src/shared/locale.ts'
import { filterLinks } from '../src/shared/search.ts'

test('one host translation supplies the sidebar and search unless a link has its own title', () => {
  const page = { title: 'Editorial queue', url: '/office/posts' }
  registerMessages('ru', { 'Editorial queue': 'Редакция' })
  assert.equal(sidebarLink(page, 'ru', undefined).text, 'Редакция')
  assert.equal(filterLinks([page], 'ru', 'редакц')[0].title, 'Редакция')
  const links = [{ id: 'editor', label: page.title, url: page.url }]
  assert.equal(localizedHeaderLinks(links, 'ru')[0].label, 'Редакция')
  assert.equal(sidebarLink({ ...page, titles: { ru: 'Черновики' } }, 'ru', undefined).text, 'Черновики')
  assert.equal(page.title, 'Editorial queue')
})

test('the sidebar isolates accounts, preserves a legacy default and adapts even if storage is blocked', t => {
  const values = new Map<string, string>()
  const storage = Object.getOwnPropertyDescriptor(globalThis, 'localStorage')
  const browser = Object.getOwnPropertyDescriptor(globalThis, 'window')
  t.after(() => {
    for (const [key, descriptor] of [['localStorage', storage], ['window', browser]] as const) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else Reflect.deleteProperty(globalThis, key)
    }
  })
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { matchMedia: () => ({ matches: true }) } })
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
  } })
  const panel = { url: '/staff/workspace', entries: {}, scope: 'a' }
  const first = sidebarStorageKey(panel)
  const second = sidebarStorageKey({ ...panel, scope: 'b' })
  assert.equal(sidebarClosed(first), true)
  values.set('flint.sidebar.closed', 'false')
  assert.equal(sidebarClosed(first), false)
  saveSidebar(true, first)
  assert.equal(sidebarClosed(first), true)
  assert.equal(sidebarClosed(second), false)
  assert.equal(sidebarClosed(sidebarStorageKey({ ...panel, url: '/other/workspace' })), false)
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, get() { throw new Error('blocked') } })
  assert.equal(sidebarClosed(second), true)
  assert.doesNotThrow(() => saveSidebar(false, second))
})

test('header keeps the configured actions once and moves preferences to the narrow links menu', () => {
  const operations = { id: 'flint.operations' }
  const search = { id: 'flint.search' }
  const profile = { id: 'flint.profile' }
  const custom = { id: 'host.reviews' }
  const theme = { id: 'flint.theme' }
  const inbox = { id: 'flint.inbox' }
  const header = [operations, custom, search, theme, profile, inbox]
  assert.deepEqual(headerGroups(header), [
    { key: 'search', entries: [search] },
    { key: 'links', entries: [] },
    { key: 'actions', entries: [operations, custom, theme, profile, inbox] },
  ])
  assert.deepEqual(headerGroups(header, true), [
    { key: 'search', entries: [search] },
    { key: 'actions', entries: [operations, profile, inbox] },
    { key: 'links', entries: [custom, theme] },
  ])
})

test('header links preserve the authorized order and URLs, localize labels and omit unknown icons', () => {
  const images = '/office/uploads?filter.images=true'
  const links = [
    { id: 'files', label: 'Images', labels: { ru: 'Изображения' }, url: images, icon: 'folder', count: 3 },
    { id: 'reports', label: 'Reports', url: '/office/reports', icon: 'constructor', count: 0 },
  ]
  assert.deepEqual(localizedHeaderLinks(undefined, 'en'), [])
  assert.deepEqual(localizedHeaderLinks(links, 'ru-RU'), [
    { id: 'files', label: 'Изображения', url: images, icon: 'folder', count: 3 },
    { id: 'reports', label: 'Reports', url: '/office/reports', icon: undefined, count: undefined },
  ])
  assert.equal(localizedHeaderLinks(links, 'en')[0].label, 'Images')
})

test('only visible links receive localized badges including grouped and compact entries', () => {
  const files = { id: 'files', parent: 'content', url: '/panel/files', title: 'Files', titles: { ru: 'Файлы' } }
  const badges = {
    files: { icon: 'folder', text: 'New', texts: { ru: 'Новое' }, tone: 'success' as const },
    private: { count: 14 },
  }
  const groups = groupedNavigation({
    navigation: [files], navigationGroups: [{ id: 'content', title: 'Content' }], navigationBadges: badges,
  }, 'ru')
  assert.equal(groups.length, 1)
  const section = groups[0]
  assert.ok('group' in section)
  assert.equal(section.children.length, 1)
  assert.equal(section.children[0].tooltip, 'Файлы (Новое)')
  assert.equal(section.children[0].icon, 'folder')
  const counted = sidebarLink(files, 'en', { files: { icon: 'constructor', count: 14, text: 'New' } })
  assert.equal(counted.icon, 'grid')
  assert.equal(counted.tooltip, 'Files (14)')
  assert.equal(sidebarLink(files, 'en', { files: { count: 0 } }).label, '')
  assert.equal(sidebarLink(files, 'en', {}).tooltip, 'Files')
  const declared = { ...files, icon: 'document' }
  assert.equal(sidebarLink(declared, 'en', {}).icon, 'document')
  assert.equal(sidebarLink(declared, 'en', { files: { count: 1 } }).icon, 'document')
  assert.equal(sidebarLink(declared, 'en', { files: { icon: 'constructor' } }).icon, 'document')
  assert.equal(sidebarLink(declared, 'en', badges).icon, 'folder')
})

function badgeRouter(t: TestContext) {
  const location = new URL('https://app.test/panel/products?page=1')
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location } })
  t.after(() => Reflect.deleteProperty(globalThis, 'window'))
  const events = new Map<string, (event: object) => void>()
  const reloads: { url: string, options: ReloadOptions, finish: () => void, cancelled: boolean }[] = []

  function start(id: string, options: ReloadOptions = {}) {
    const visit = { id, prefetch: false, cancelled: false, interrupted: false, ...options }
    const event = { detail: { visit } }
    function finish() {
      events.get('finish')!(event)
      options.onFinish?.(visit as never)
    }
    events.get('before')!(event)
    options.onCancelToken?.({ cancel() {
      visit.cancelled = true
      finish()
    } })
    events.get('start')!(event)
    return { visit, finish }
  }
  installNavigationBadges({
    on(name: string, listener: (event: object) => void) {
      events.set(name, listener)
    },
    reload(options: ReloadOptions) {
      const { visit, finish } = start('badge-' + reloads.length, options)
      reloads.push({ url: location.href, options, finish, get cancelled() { return visit.cancelled } })
    },
  } as unknown as Router)
  return { start, location, reloads }
}

test('badge updates preserve the form, coalesce bursts and defer to foreground navigation', async t => {
  const { start, reloads } = badgeRouter(t)
  refreshNavigationBadges()
  refreshNavigationBadges()
  refreshNavigationBadges()
  assert.equal(reloads.length, 1)
  assert.deepEqual(reloads[0].options.only, ['navigationBadges'])
  assert.equal(reloads[0].options.preserveErrors, true)
  assert.equal(reloads[0].options.showProgress, false)
  reloads[0].finish()
  await Promise.resolve()
  assert.equal(reloads.length, 2)
  refreshNavigationBadges()
  start('preview', { prefetch: true }).finish()
  assert.equal(reloads[1].cancelled, false)
  start('edit').finish()
  assert.equal(reloads[1].cancelled, true)
  await Promise.resolve()
  assert.equal(reloads.length, 2)
})

test('refresh during navigation waits for the final URL, including an interrupted visit', async t => {
  const { start, location, reloads } = badgeRouter(t)
  const filter = start('filter')
  refreshNavigationBadges()
  refreshNavigationBadges()
  assert.equal(reloads.length, 0)
  filter.visit.interrupted = true
  filter.finish()
  const pagination = start('pagination')
  const locale = start('locale')
  await Promise.resolve()
  assert.equal(reloads.length, 0)
  locale.finish()
  await Promise.resolve()
  assert.equal(reloads.length, 0)
  location.search = '?page=2'
  pagination.finish()
  await Promise.resolve()
  assert.equal(reloads.length, 1)
  assert.equal(reloads[0].url, location.href)
  location.hash = '#details'
  const stale = { url: '/panel/products?page=1' }
  reloads[0].options.onBeforeUpdate?.(stale as never)
  assert.equal(stale.url, '/panel/products?page=2#details')
  const redirect = { url: '/panel/login' }
  reloads[0].options.onBeforeUpdate?.(redirect as never)
  assert.equal(redirect.url, '/panel/login')
})

test('history cancellation drops a pending refresh and does not block later requests', async t => {
  const { start, reloads } = badgeRouter(t)
  const filter = start('filter')
  refreshNavigationBadges()
  filter.visit.cancelled = true
  filter.finish()
  await Promise.resolve()
  assert.equal(reloads.length, 0)
  refreshNavigationBadges()
  assert.equal(reloads.length, 1)
})
