import assert from 'node:assert/strict'
import test from 'node:test'

import { activeSetting, settingsNavigation, singleProfileRole } from '../src/shared/settings.ts'
import { installSettingsNavigation, settingsDraft } from '../src/shared/settingsDraft.ts'

test('module settings keep their authorized URLs and scope under a custom prefix', () => {
  const groups = settingsNavigation([
    { id: 'theme', group: 'interface', title: 'Theme', url: '/ops/settings/interface' },
    { id: 'alerts', group: 'security', title: 'Alerts', url: '/ops/alerts', inertia: true },
    { id: 'reviews', group: 'security', project: true, title: 'Reviews', url: '/ops/catalog/review', inertia: true },
    { id: 'hidden', group: 'security', project: true, title: 'No URL' },
  ])
  assert.deepEqual(groups.map(group => [group.title, group.links.map(link => link.url)]), [
    ['Personal settings', ['/ops/settings/interface', '/ops/alerts']],
    ['Project settings', ['/ops/catalog/review']],
  ])
  assert.deepEqual(settingsNavigation([]), [])
})

test('a single role moves to the identity only if it has no scope or additional roles', () => {
  const profile = { name: 'Owner', email: 'owner@example.test', profileUrl: '/panel/profile' }
  assert.equal(singleProfileRole({ ...profile, role: 'Owner' }), 'Owner')
  assert.equal(singleProfileRole({ ...profile, roles: [{ name: 'Reviewer' }] }), 'Reviewer')
  assert.equal(singleProfileRole({ ...profile, roles: [{ name: 'Reviewer', scope: 'Site' }] }), undefined)
  assert.equal(singleProfileRole({ ...profile, role: 'Owner', roles: [{ name: 'Reviewer' }] }), undefined)
})

test('the narrow settings menu resolves the same current link as the sidebar', () => {
  const links = settingsNavigation([
    { id: 'appearance', group: 'appearance', title: 'Palette' },
    { id: 'review', group: 'security', title: 'Review', url: '/ops/review' },
  ]).flatMap(group => group.links)
  assert.equal(links.find(link => activeSetting(link, 'appearance'))?.id, 'section:appearance')
  assert.equal(links.find(link => activeSetting(link, undefined, undefined, '/ops/review'))?.id, 'link:review')
})

test('standalone appearance and links to CRUD both guard the draft on exit', t => {
  const location = new URL('https://example.test/office/appearance')
  const tab = Object.assign(new EventTarget(), { location })
  const doc = Object.assign(new EventTarget(), { querySelector: () => ({ content: '/office' }) })
  for (const [key, value] of Object.entries({ window: tab, document: doc })) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, key)
    Object.defineProperty(globalThis, key, { configurable: true, value })
    t.after(() => {
      if (previous) Object.defineProperty(globalThis, key, previous)
      else Reflect.deleteProperty(globalThis, key)
    })
  }
  type Handler = (event: unknown) => unknown
  const before = new Set<Handler>()
  let navigate: Handler
  const router = {
    on(name: string, handler: Handler) {
      if (name === 'before') before.add(handler)
      if (name === 'navigate') navigate = handler
      return () => before.delete(handler)
    },
  } as unknown as Parameters<typeof installSettingsNavigation>[0]
  installSettingsNavigation(router, {})
  function blocked(path: string, method = 'get') {
    const visit = { url: new URL(path, location), method, headers: {}, only: [] }
    return [...before].some(handler => handler({ detail: { visit } }) === false)
  }
  const draft = settingsDraft({ palette: 'ocean', fill: 'palette', start: '', end: '', revision: '1' })
  draft.set({ palette: 'violet' })
  assert.equal(blocked('/office'), true)
  navigate!({ detail: { page: { url: location.href, props: {
    profile: { accountUrl: '/office/auth/account?section=account', securityUrl: '/office/auth/account?section=security' },
    settingsItems: [
      { group: 'security', project: true, url: '/office/reviews/create', inertia: true },
      { group: 'security', project: true, url: '/office/alerts#email', settingsPage: true, inertia: true },
    ],
    settingsFormActions: ['/office/notifications/test?kind=email'],
  } } } })
  assert.equal(blocked('/office/auth/account?section=account'), false)
  assert.equal(blocked('/office/auth/account?section=security'), false)
  assert.equal(blocked('https://other.test/office/auth/account?section=security'), true)
  assert.equal(blocked('/office/notifications/test?kind=email', 'post'), false)
  assert.equal(blocked('/office/notifications/test?kind=email'), true)
  assert.equal(blocked('/office/alerts'), false)
  assert.equal(blocked('/office/reviews/create'), true)
  draft.discard()
  assert.equal(blocked('/office'), false)
  tab.dispatchEvent(new Event('pagehide'))
})
