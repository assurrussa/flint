import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import { readDisplay, receiveDisplay, saveDisplay, watchDisplay, type Display } from '../src/shared/display.ts'

function page(scope: string, revision: string, textSize: Display['textSize']) {
  return { workspace: { scope, url: '/admin/settings/workspace', entries: { display: { revision, value: { textSize } } } } }
}

function watchSize(t: TestContext) {
  const sizes = new Map<string, string>()
  Object.assign(globalThis, { document: { documentElement: { style: { setProperty: sizes.set.bind(sizes) } }, querySelector: () => null } })
  t.after(() => {
    receiveDisplay({})
    Reflect.deleteProperty(globalThis, 'document')
  })
  return () => sizes.get('--flint-personal-size')
}

test('history uses the latest personal display and bases the next edit on that revision', async t => {
  const size = watchSize(t)
  const previous = page('account-a', '1', 'small')
  const back = structuredClone(previous)
  const revisions: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    const { value, revision } = JSON.parse(String(init.body))
    revisions.push(revision)
    return Response.json({ value, revision: String(Number(revision) + 1) })
  })
  receiveDisplay(previous)
  await saveDisplay(previous, { textSize: 'large' })
  receiveDisplay(back)
  assert.equal(size(), '16px')
  assert.equal(readDisplay(back).textSize, 'large')
  await saveDisplay(back, {})
  assert.equal(size(), '')
  assert.deepEqual(revisions, ['1', '2'])
  receiveDisplay(page('account-b', '1', 'small'))
  assert.equal(size(), '13px')
  receiveDisplay({})
  assert.equal(size(), '')
})

test('late display responses cannot replace newer preferences, another account or an opt-out', async t => {
  const size = watchSize(t)
  for (const [next, expected] of [
    [page('a', '3', 'standard'), '14px'], [page('b', '1', 'small'), '13px'], [{}, ''],
  ] as const) {
    const pending = Promise.withResolvers<Response>()
    const request = t.mock.method(globalThis, 'fetch', () => pending.promise)
    const first = page('a', '1', 'small')
    receiveDisplay(first)
    const save = saveDisplay(first, { textSize: 'large' })
    receiveDisplay(next)
    const stop = watchDisplay(() => assert.equal(readDisplay(next).textSize, 'standard'))
    pending.resolve(Response.json({ revision: '2', value: { textSize: 'large' } }))
    await save
    assert.equal(size(), expected)
    request.mock.restore()
    stop()
    receiveDisplay({})
  }
})
