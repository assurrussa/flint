import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import type { ReloadOptions, Router } from '@inertiajs/core'
import { groupedNavigation, localizedHeaderLinks, sidebarLink } from '../src/shared/navigation.ts'
import { installNavigationBadges, refreshNavigationBadges } from '../src/shared/navigationBadges.ts'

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
