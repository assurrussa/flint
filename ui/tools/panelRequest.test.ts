import assert from 'node:assert/strict'
import { getEventListeners } from 'node:events'
import test, { type TestContext } from 'node:test'
import { createPanelRequest, panelRequest } from '../src/shared/panelRequest.ts'
import { createEditor } from '../src/shared/editor.ts'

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

test('a reused external signal is detached after each result, error and explicit cancellation', async t => {
  setup(t)
  const control = new AbortController()
  const options = { signal: control.signal }
  const listeners = () => getEventListeners(control.signal, 'abort').length
  const state = {}
  const request = createPanelRequest(change => Object.assign(state, change))
  const execute = () => request.execute('/office/count', options)
  let calls = 0
  t.mock.method(globalThis, 'fetch', async () => {
    if (++calls === 2) throw new Error('Disconnected')
    return Response.json('failed', { status: 422 })
  })
  assert.equal((await execute())?.status, 422)
  assert.deepEqual(state, { data: 'failed', status: 422, loading: false, error: 'Request failed with status 422' })
  assert.equal(listeners(), 0)
  assert.equal(await execute(), undefined)
  assert.deepEqual(state, { data: 'failed', status: 422, loading: false, error: 'Disconnected' })
  assert.equal(listeners(), 0)
  const old = execute()
  const latest = execute()
  assert.equal(listeners(), 1)
  request.abort()
  assert.equal(listeners(), 0)
  assert.deepEqual(await Promise.all([old, latest]), [undefined, undefined])
  assert.deepEqual(state, { data: 'failed', status: 422, loading: false, error: '' })
  control.abort()
  assert.equal(await execute(), undefined)
  assert.equal(calls, 4)
  assert.equal(listeners(), 0)
})

test('external cancellation clears loading even before the transport settles and cannot overwrite its successor', async t => {
  setup(t)
  const state = {}
  const request = createPanelRequest(change => Object.assign(state, change))
  const control = new AbortController()
  const old = Promise.withResolvers<Response>()
  const current = Promise.withResolvers<Response>()
  const results = [old, current]
  let signal: AbortSignal | undefined
  t.mock.method(globalThis, 'fetch', (_: string, init: RequestInit) => {
    signal = init.signal!
    return results.shift()!.promise
  })
  const first = request.execute('/office/first', { signal: control.signal })
  const reason = new Error('Cancelled by host')
  control.abort(reason)
  assert.equal(signal?.reason, reason)
  assert.deepEqual(state, { loading: false, error: '' })
  const second = request.execute('/office/second')
  old.reject(reason)
  assert.equal(await first, undefined)
  assert.deepEqual(state, { loading: true, error: '' })
  current.resolve(Response.json('latest'))
  assert.equal((await second)?.data, 'latest')
  assert.deepEqual(state, { data: 'latest', status: 200, loading: false, error: '' })
})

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

test('live validation opts into the native protocol on mutation URLs only', async t => {
  setup(t)
  const send = t.mock.method(globalThis, 'fetch', async (_url, init) => {
    const headers = new Headers(init.headers)
    assert.equal(headers.get('Precognition'), 'true')
    assert.equal(headers.get('Precognition-Validate-Only'), 'title,notes')
    return new Response(null, { status: 204, headers: { 'Precognition-Success': 'true' } })
  })
  await panelRequest('/office/reviews', { method: 'PATCH', precognition: ['title', 'notes'] })
  await assert.rejects(panelRequest('/office/reviews', { precognition: true }), /POST/)
  await assert.rejects(panelRequest('/elsewhere', { method: 'POST', precognition: true }), /panel/)
  assert.equal(send.mock.callCount(), 1)
})

test('a live validation result cannot overwrite a newer edit or leave an error after correction', async t => {
  setup(t)
  let complete!: (response: Response) => void
  const late = new Promise<Response>(resolve => { complete = resolve })
  const requests: RequestInit[] = []
  const valid = () => new Response(null, { status: 204, headers: { 'Precognition-Success': 'true' } })
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    requests.push(init)
    if (requests.length === 1) return late
    if (requests.length === 2) return Response.json({ errors: { value: ['Current error'] } }, { status: 422 })
    return valid()
  })
  const editor = createEditor({
    mode: 'create', submitUrl: '/office/reviews',
    resource: {
      key: 'reviews', url: '/office/reviews', title: 'Reviews', canCreate: true,
      fields: [{ key: 'title', kind: 'text', label: 'Title', read: true, create: true, update: true,
        required: false, nullable: false, filter: false, precognitive: true }],
    },
  }, () => {})
  editor.set('title', 'old')
  const previous = editor.validateField('title')
  editor.set('title', 'new')
  await editor.validateField('title')
  assert.equal(requests[0]!.signal?.aborted, true)
  assert.deepEqual(JSON.parse(String(requests[1]!.body)), { value: 'new' })
  complete(valid())
  await previous
  assert.equal(editor.getState().errors.title, 'Current error')
  editor.set('title', 'valid')
  await editor.validateField('title')
  assert.equal(editor.getState().errors.title, undefined)
})
