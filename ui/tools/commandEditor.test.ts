import assert from 'node:assert/strict'
import test from 'node:test'

import {
  createCommandEditorState, type CommandApplyRequest, type CommandEditorOptions,
} from '../src/shared/commandEditor.ts'

const preview = async () => ({ status: 200, data: { version: 'opaque:1', summary: 'Update 2 entries' } })
const applied = { status: 200, data: { applied: true } }

test('a command requires a current preview, ignores duplicate submits and freezes the approved input', async () => {
  const delayed = Promise.withResolvers<void>()
  const requests: CommandApplyRequest[] = []
  const input = { tags: ['A'] }
  const editor = createCommandEditorState(input, {
    preview,
    apply: async request => {
      requests.push(request)
      await delayed.promise
      return applied
    },
  })
  await editor.confirm()
  await editor.preview()
  assert.equal(editor.getState().confirmation?.summary, 'Update 2 entries')
  editor.setValue('tags', ['B'])
  await editor.confirm()
  assert.equal(requests.length, 0)
  await editor.preview()
  const saving = editor.confirm()
  await editor.confirm()
  editor.setValue('tags', ['C'])
  assert.equal(editor.getState().busy, true)
  assert.equal(requests.length, 1)
  assert.deepEqual(requests[0].values.tags, ['B'])
  assert.ok(Object.isFrozen(requests[0].values.tags))
  assert.equal(requests[0].version, 'opaque:1')
  assert.ok(requests[0].requestId)
  delayed.resolve()
  await saving
  assert.equal(editor.getState().dirty, false)
  assert.equal(editor.getState().applied, true)
  await editor.confirm()
  assert.equal(requests.length, 1)
})

test('editing cancels a stale preview even if the transport ignores abort', async () => {
  const delayed = Promise.withResolvers<void>()
  let signal: AbortSignal | undefined
  const editor = createCommandEditorState({ count: 1 }, {
    preview: async request => {
      signal = request.signal
      await delayed.promise
      return preview()
    },
    apply: async () => assert.fail(),
  })
  const running = editor.preview()
  editor.setValue('count', 2)
  assert.equal(signal?.aborted, true)
  delayed.resolve()
  await running
  assert.equal(editor.getState().confirmation, undefined)
  assert.equal(editor.getState().busy, false)
})

test('validation, access denial and conflict require another preview', async () => {
  for (const status of [422, 403, 409]) {
    let calls = 0
    const editor = createCommandEditorState({ count: 1 }, {
      preview,
      apply: async () => {
        calls++
        return { status, data: { message: 'rejected', errors: { count: 'invalid' } } }
      },
    })
    editor.setValue('count', 3)
    await editor.preview()
    await editor.confirm()
    await editor.confirm()
    assert.equal(calls, 1)
    const state = editor.getState()
    assert.equal(state.values.count, 3)
    assert.equal(state.confirmation, undefined)
    assert.equal(state.canRetry, false)
    if (status === 422) assert.equal(state.errors.count, 'invalid')
    if (status === 403) assert.equal(state.denied, 403)
    if (status === 409) assert.equal(state.phase, 'conflict')
  }
})

test('malformed preview grants no confirmation and can be repeated without an apply', async () => {
  let calls = 0
  const editor = createCommandEditorState({}, {
    preview: async () => ++calls === 1 ? { status: 200, data: { summary: 'missing token' } } : preview(),
    apply: async () => assert.fail(),
  })
  await editor.preview()
  assert.equal(editor.getState().confirmation, undefined)
  assert.equal(editor.getState().canRetry, false)
  await editor.confirm()
  await editor.preview()
  assert.equal(editor.getState().confirmation?.version, 'opaque:1')
})

test('unknown writes lock input, only explicit idempotent retries reuse the exact body', async () => {
  const failures: CommandEditorOptions['apply'][] = [
    async () => { throw new Error('lost response') },
    async () => ({ status: 503 }),
    async () => ({ status: 200, data: {} }),
  ]
  for (const failure of failures) {
    for (const idempotent of [false, true]) {
      const bodies: unknown[] = []
      const editor = createCommandEditorState({ count: 1 }, {
        idempotent, preview,
        apply: async request => {
          const { signal, ...body } = request
          assert.equal(signal.aborted, false)
          bodies.push(body)
          return bodies.length === 1 ? failure(request) : applied
        },
      })
      await editor.preview()
      await editor.confirm()
      assert.equal(editor.getState().phase, 'unknown')
      assert.equal(editor.getState().canRetry, idempotent)
      editor.setValue('count', 2)
      editor.reset()
      await editor.preview()
      await editor.confirm()
      assert.equal(editor.getState().values.count, 1)
      assert.equal(bodies.length, 1)
      await Promise.all([editor.retry(), editor.retry()])
      assert.equal(bodies.length, idempotent ? 2 : 1)
      if (idempotent) assert.deepEqual(bodies[0], bodies[1])
      assert.equal(editor.getState().applied, idempotent)
    }
  }
})

test('a rejected retry cannot erase an unresolved command or change its key', async () => {
  for (const status of [429, 403, 409, 422]) {
    const ids: string[] = []
    const editor = createCommandEditorState({ count: 1 }, {
      idempotent: true, preview,
      apply: async ({ requestId }) => {
        ids.push(requestId)
        if (ids.length === 1) return { status: 503 }
        if (ids.length === 2) return { status }
        return applied
      },
    })
    await editor.preview()
    await editor.confirm()
    await editor.retry()
    assert.equal(editor.getState().phase, 'unknown')
    assert.equal(editor.getState().canRetry, true)
    editor.setValue('count', 2)
    await editor.preview()
    await editor.confirm()
    assert.equal(editor.getState().values.count, 1)
    await editor.retry()
    assert.equal(editor.getState().applied, true)
    assert.deepEqual(ids, [ids[0], ids[0], ids[0]])
  }
})
