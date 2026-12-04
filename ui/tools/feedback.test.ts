import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import { beginProgress, confirmAction, installFeedback, notify, type Notification } from '../src/shared/feedback.ts'

const request = { title: 'Delete the record?', confirmLabel: 'Delete', danger: true }
const notice: Notification = { type: 'success', message: 'Record deleted.' }

function browser(t: TestContext) {
  const events = new Map<string, (event: object) => void>()
  const nodes: { className: string; hidden: boolean }[] = []
  const document = {
    body: { append() {} },
    activeElement: { isConnected: true },
    createElement() {
      const element = { className: '', hidden: false, append() {}, setAttribute() {}, remove() {} }
      nodes.push(element)
      return element
    },
  }
  const window = Object.assign(new EventTarget(), { location: { href: 'https://app.test/admin/categories' } })
  for (const [name, value] of Object.entries({ document, window })) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => {
      if (previous) Object.defineProperty(globalThis, name, previous)
      else Reflect.deleteProperty(globalThis, name)
    })
  }
  const router = {
    on(name: string, callback: (event: object) => void) {
      events.set(name, callback)
      return () => events.delete(name)
    },
  } as unknown as Parameters<typeof installFeedback>[0]
  return { router, nodes, events, document }
}

test('feedback providers can be disabled and replaced independently', async t => {
  const { router } = browser(t)
  const received: Notification[] = []
  const confirmDisabled = installFeedback(router, text => text, {
    confirm: false, notify: value => { received.push(value) },
  })
  assert.equal(await confirmAction(request), false)
  notify(notice)
  assert.deepEqual(received, [notice])
  confirmDisabled()

  const notifyDisabled = installFeedback(router, text => text, {
    confirm: value => value.danger === true, notify: false,
  })
  assert.equal(await confirmAction(request), true)
  notify({ type: 'info', message: 'List refreshed.' })
  assert.deepEqual(received, [notice])
  notifyDisabled()
  assert.equal(await confirmAction(request), false)
})

test('a pending confirmation rejects reentry, navigation, and a disconnected trigger', async t => {
  const { router, events, document } = browser(t)
  let answer: (value: boolean) => void = () => {}
  let signal: AbortSignal | undefined
  const dispose = installFeedback(router, text => text, {
    notify: false,
    confirm: (_, cancellation) => new Promise(resolve => {
      answer = resolve
      signal = cancellation
    }),
  })
  const pending = confirmAction(request)
  assert.equal(await confirmAction(request), false)
  events.get('navigate')?.({})
  assert.equal(signal?.aborted, true)
  answer(true)
  assert.equal(await pending, false)

  const stale = confirmAction(request)
  await Promise.resolve()
  document.activeElement.isConnected = false
  answer(true)
  assert.equal(await stale, false)
  dispose()
})

test('one delayed progress bar tracks overlapping Inertia and JSON requests', t => {
  const { router, nodes, events } = browser(t)
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const dispose = installFeedback(router, text => text, { notify: false })
  const progress = nodes.find(node => node.className === 'flint-request-progress')!
  const fast = beginProgress()
  fast()
  t.mock.timers.tick(250)
  assert.equal(progress.hidden, true)

  const visit = { detail: { visit: { id: 'slow', showProgress: true, prefetch: false } } }
  events.get('start')?.(visit)
  const endJSON = beginProgress()
  t.mock.timers.tick(249)
  assert.equal(progress.hidden, true)
  t.mock.timers.tick(1)
  assert.equal(progress.hidden, false)
  events.get('finish')?.(visit)
  assert.equal(progress.hidden, false)
  endJSON()
  endJSON()
  assert.equal(progress.hidden, true)
  dispose()
})
