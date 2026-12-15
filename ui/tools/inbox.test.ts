import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { setImmediate } from 'node:timers/promises'

import { createInbox, refreshNotificationCenter } from '../src/shared/inbox.ts'

const url = '/office/notifications'
const summaryUrl = url + '/summary'
const itemsUrl = url + '/items'
const center = { url, summaryUrl, itemsUrl, unread: 1, intervalSeconds: 30 }
const first = {
  id: '123', kind: 'report.ready', title: 'Report ready', message: 'Open the report.', createdAt: '2026-01-01T00:00:00Z',
  readUrl: url + '/123/read', url: '/office/reports',
}
const list = { unread: 1, items: [first], readAllUrl: url + '/read?through=123' }

function mount(t: TestContext, { intervalSeconds = 30, history = false, scope = '' } = {}) {
  const tab = Object.assign(new EventTarget(), {
    hidden: false,
    querySelector: (selector: string) => selector.includes('flint-base-path') && { content: '/office' },
  })
  Object.defineProperty(globalThis, 'document', { configurable: true, value: tab })
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location: { href: 'https://test.local' + url } } })
  const requests: { method: string, path: string, signal: AbortSignal, answer: (data: unknown, status?: number) => Promise<void> }[] = []
  t.mock.timers.enable({ apis: ['setTimeout'] })
  // Intentionally deliver even cancelled requests to catch late stale updates.
  t.mock.method(globalThis, 'fetch', (input: string, init: RequestInit) => new Promise<Response>(resolve => {
    const target = new URL(input)
    requests.push({
      path: target.pathname + target.search, method: init.method!, signal: init.signal!,
      async answer(data, status = 200) {
        resolve(Response.json(data, { status }))
        await setImmediate()
      },
    })
  }))
  const query = scope && '?scope=' + scope
  const controller = createInbox({ ...center, intervalSeconds, itemsUrl: itemsUrl + query, summaryUrl: summaryUrl + query }, history)
  const stop = controller.start()
  t.after(() => {
    stop()
    Reflect.deleteProperty(globalThis, 'document')
    Reflect.deleteProperty(globalThis, 'window')
  })
  function hide(hidden: boolean) {
    tab.hidden = hidden
    tab.dispatchEvent(new Event('visibilitychange'))
  }
  return { requests, controller, stop, hide }
}

test('only the count polls on visible tabs and a discarded response cannot repopulate the bell', async t => {
  const { requests, controller, stop, hide } = mount(t)
  t.mock.timers.tick(29_999)
  assert.equal(requests.length, 0)
  t.mock.timers.tick(1)
  assert.equal(requests[0].path, summaryUrl)
  hide(true)
  assert.ok(requests[0].signal.aborted)
  t.mock.timers.tick(60_000)
  refreshNotificationCenter()
  assert.equal(requests.length, 1)
  hide(false)
  await requests[1].answer({ unread: 7 })
  await requests[0].answer({ unread: 0 })
  assert.equal(controller.getState().unread, 7)
  refreshNotificationCenter()
  assert.equal(requests[2].path, summaryUrl)
  stop()
  await requests[2].answer({ unread: 0 })
  refreshNotificationCenter()
  t.mock.timers.tick(60_000)
  assert.equal(requests.length, 3)
  assert.equal(controller.getState().unread, 7)
})

test('opening the bell loads a preview, never writes, and polling cannot advance the read-all boundary', async t => {
  const { controller, requests } = mount(t)
  controller.toggle(true)
  assert.equal(requests[0].path, itemsUrl + '?limit=5')
  controller.toggle(false)
  await requests[0].answer(list)
  assert.equal(controller.getState().preview.page, undefined)
  controller.toggle(true)
  await requests[1].answer(list)
  t.mock.timers.tick(30_000)
  assert.equal(requests[2].path, summaryUrl)
  await requests[2].answer({ unread: 2 })
  assert.equal(controller.getState().unread, 2)
  assert.ok(requests.every(request => request.method === 'GET'))
  refreshNotificationCenter()
  void controller.mark('preview')
  void controller.mark('preview')
  assert.equal(requests.length, 5)
  assert.equal(requests[4].path, list.readAllUrl)
  assert.equal(requests[4].method, 'POST')
  await requests[4].answer({ unread: 1 })
  await requests[3].answer({ unread: 2 })
  assert.equal(controller.getState().unread, 1)
  await requests[5].answer({ ...list, items: [{ ...first, id: '124' }] })
  assert.equal(controller.getState().preview.page?.items[0].id, '124')
})

test('history preserves filters across cursor pagination and refreshes both lists on read', async t => {
  const { controller, requests } = mount(t, { history: true, intervalSeconds: 0 })
  assert.equal(requests[0].path, itemsUrl)
  await requests[0].answer(list)
  t.mock.timers.tick(90_000)
  assert.equal(requests.length, 1)
  void controller.filter(true)
  assert.equal(requests[1].path, itemsUrl + '?unread=1')
  await requests[1].answer({ ...list, next: 'opaque/+' })
  void controller.next()
  assert.equal(requests[2].path, itemsUrl + '?unread=1&after=opaque%2F%2B')
  await requests[2].answer(list)
  assert.ok(controller.getState().previous)
  void controller.previous()
  assert.equal(requests[3].path, itemsUrl + '?unread=1')
  await requests[3].answer(list)
  assert.ok(!controller.getState().previous)
  controller.toggle(true)
  await requests[4].answer(list)
  void controller.mark('history', controller.getState().history.page!.items[0])
  assert.equal(requests[5].path, first.readUrl)
  assert.equal(requests[5].method, 'POST')
  await requests[5].answer({ unread: 0 })
  await requests[7].answer({ ...list, unread: 0, items: [] })
  await requests[6].answer({ ...list, unread: 1 })
  assert.equal(controller.getState().unread, 0)
  assert.deepEqual(controller.getState().history.page?.items, [])
  assert.ok(controller.getState().unreadOnly)
})

test('a failed read remains actionable and a subsequent denial clears private history and preview', async t => {
  const { controller, requests } = mount(t, { history: true })
  await requests[0].answer(list)
  void controller.mark('history')
  await requests[1].answer({}, 500)
  assert.ok(controller.getState().history.error)
  assert.ok(!controller.getState().saving)
  assert.equal(controller.getState().history.page?.items[0].readAt, undefined)
  controller.toggle(true)
  await requests[2].answer(list)
  refreshNotificationCenter()
  await requests[3].answer({}, 403)
  assert.ok(controller.getState().denied)
  assert.equal(controller.getState().unread, 0)
  assert.equal(controller.getState().preview.page, undefined)
  assert.equal(controller.getState().history.page, undefined)
  t.mock.timers.tick(60_000)
  assert.equal(requests.length, 4)
})

test('a scope change in another tab clears both feeds and cancels late pagination', async t => {
  const { controller, requests, hide } = mount(t, { history: true, scope: 'original' })
  assert.equal(requests[0].path, itemsUrl + '?scope=original')
  await requests[0].answer(list)
  controller.toggle(true)
  assert.equal(requests[1].path, itemsUrl + '?scope=original&limit=5')
  await requests[1].answer(list)
  void controller.filter(true)
  assert.equal(requests[2].path, itemsUrl + '?scope=original&unread=1')
  await requests[2].answer({ ...list, next: 'cursor' })
  void controller.next()
  assert.equal(requests[3].path, itemsUrl + '?scope=original&unread=1&after=cursor')
  hide(true)
  hide(false)
  assert.equal(requests[4].path, summaryUrl + '?scope=original')
  await requests[4].answer({ code: 'inbox_scope_changed' }, 403)
  assert.ok(requests[3].signal.aborted)
  await requests[3].answer(list)
  assert.equal(controller.getState().denied, 'Your notification inbox changed. Reload the page.')
  assert.equal(controller.getState().unread, 0)
  assert.equal(controller.getState().preview.page, undefined)
  assert.equal(controller.getState().history.page, undefined)
  refreshNotificationCenter()
  controller.toggle(true)
  t.mock.timers.tick(60_000)
  assert.equal(requests.length, 5)
})

test('a changed scope blocks the first bell request even before a feed is loaded', async t => {
  const { controller, requests } = mount(t, { scope: 'original' })
  refreshNotificationCenter()
  assert.equal(requests[0].path, summaryUrl + '?scope=original')
  await requests[0].answer({ code: 'inbox_scope_changed' }, 403)
  assert.equal(controller.getState().unread, 0)
  controller.toggle(true)
  assert.equal(controller.getState().denied, 'Your notification inbox changed. Reload the page.')
  assert.equal(requests.length, 1)
})

test('an unsuccessful read cannot restore a closed preview or strand a newly opened one', async t => {
  const { controller, requests } = mount(t, { history: true })
  await requests[0].answer(list)
  controller.toggle(true)
  await requests[1].answer(list)
  void controller.mark('preview')
  controller.toggle(false)
  await requests[2].answer({}, 500)
  assert.equal(controller.getState().preview.page, undefined)
  void controller.mark('history')
  controller.toggle(true)
  assert.ok(controller.getState().preview.loading)
  await requests[3].answer({}, 500)
  assert.ok(controller.getState().history.error)
  assert.equal(requests[4].path, itemsUrl + '?limit=5')
  await requests[4].answer(list)
  assert.deepEqual(controller.getState().preview.page, list)
})
