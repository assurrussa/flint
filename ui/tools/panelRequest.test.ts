import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { panelRequest } from '../src/shared/panelRequest.ts'

function setup(t: TestContext, base = '/office') {
  const meta = { 'csrf-token': { content: 'before' }, 'flint-session-binding': { content: 'a'.repeat(64) }, 'flint-base-path': { content: base } }
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location: { href: 'https://example.test/office/reviews' } } })
  Object.defineProperty(globalThis, 'document', { configurable: true, value: {
    querySelector: (selector: string) => Object.entries(meta).find(([key]) => selector.includes(key))?.[1],
  } })
  t.after(() => {
    Reflect.deleteProperty(globalThis, 'document')
    Reflect.deleteProperty(globalThis, 'window')
  })
}

test('only current panel targets acquire request credentials', async t => {
  setup(t)
  const send = t.mock.method(globalThis, 'fetch', async () => Response.json({}))
  for (const url of ['', '//outside.test/office', 'https://u@example.test/office', '/office-old/items', '/office/../other',
    '/office/%2e%2e/other', '/office/..%2fother', '/office/%252e%252e/other', '/office\\..\\other', 'data:,test']) {
    await assert.rejects(panelRequest(url, { method: 'POST' }), TypeError)
  }
  assert.equal(send.mock.callCount(), 0)
})

test('panelRequest preserves arbitrary JSON and the HTTP response', async t => {
  setup(t, '/')
  const replies = [Response.json([1, 2]), Response.json(null), Response.json(42), Response.json(false),
    Response.json('error', { status: 422 }), new Response(null, { status: 204 }), new Response('<html>')]
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    assert.equal(init.redirect, 'error')
    assert.equal(new Headers(init.headers).has('X-CSRF-TOKEN'), false)
    return replies.shift()!
  })
  for (const value of [[1, 2], null, 42, false, 'error', undefined]) {
    const result = await panelRequest('/api')
    assert.deepEqual(result.data, value)
    assert.equal(result.response.ok, value !== 'error')
  }
  await assert.rejects(panelRequest('/api'), TypeError)
})

test('panelRequest retains the body across same-session recovery and respects cancellation', async t => {
  setup(t)
  const abort = new AbortController()
  const send = t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    assert.equal(url, 'https://example.test/office/write')
    assert.equal(init.redirect, 'error')
    assert.equal(init.body, '[1,2]')
    assert.equal(init.signal, abort.signal)
    abort.signal.throwIfAborted()
    const headers = new Headers(init.headers)
    assert.equal(headers.get('X-Flint-Session-Binding'), 'a'.repeat(64))
    if (headers.get('X-CSRF-TOKEN') === 'after') return Response.json({ saved: true })
    return new Response(null, { status: 419, headers: {
      'X-Flint-CSRF-Recovery': 'same-session', 'X-Flint-CSRF-Mismatch': '1', 'X-Flint-CSRF-Token': 'after',
    } })
  })
  const write = () => panelRequest('/office/write', { method: 'POST', body: [1, 2], signal: abort.signal })
  assert.deepEqual((await write()).data, { saved: true })
  assert.equal(send.mock.callCount(), 2)
  abort.abort()
  await assert.rejects(write(), { name: 'AbortError' })
})
