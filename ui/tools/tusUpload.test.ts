import assert from 'node:assert/strict'
import test from 'node:test'

import { matchesUploadPrefix, tusUploadChoice, uploadFingerprint, waitForTusReceipt } from '../src/shared/tusUpload.ts'

test('a long pending TUS receipt stays pending at a capped cadence until the server confirms it', async () => {
  const { signal } = new AbortController()
  const delays: number[] = []
  let reads = 0
  const payload = await waitForTusReceipt(async () => {
    return ++reads <= 45 ? new Response(null, { status: 202 }) : Response.json({ ready: true, receipt: 'staged' })
  }, signal, async (observed, ms) => {
    assert.equal(observed, signal)
    delays.push(ms)
  })

  assert.deepEqual(payload, { ready: true, receipt: 'staged' })
  assert.equal(reads, 46)
  assert.equal(delays.length, 45)
  assert.deepEqual(delays.slice(0, 8), [1_000, 1_000, 1_000, 1_000, 2_000, 4_000, 8_000, 10_000])
  assert.ok(delays.slice(8).every(delay => delay === 10_000))
})

test('leaving an edit form cancels the pending wait without sending another request', async () => {
  const controller = new AbortController()
  const reason = new Error('left the form')
  let reads = 0
  const result = waitForTusReceipt(async () => {
    reads++
    return new Response(null, { status: 202 })
  }, controller.signal)

  await Promise.resolve() // Let the pending response install its abortable wait.
  controller.abort(reason)
  await assert.rejects(result, err => err === reason)
  assert.equal(reads, 1)
})

test('permission, not-found, server and unconfirmed responses do not mark a TUS receipt ready', async () => {
  for (const response of [
    new Response(null, { status: 403 }),
    new Response(null, { status: 404 }),
    new Response(null, { status: 503 }),
    Response.json({ ready: false }),
  ]) {
    let reads = 0
    await assert.rejects(waitForTusReceipt(async () => {
      reads++
      return response
    }, new AbortController().signal, async () => assert.fail('only pending responses may wait')),
    /The upload is not available/)
    assert.equal(reads, 1)
  }
})


test('processing is opt-in and resumes only an upload with the same server-selected metadata', () => {
  const config = {
    endpoint: '/admin/media/tus', chunkSize: 64, statusUrl: '/admin/status',
    metadata: { context: 'original', entity_type: 'flint_product' },
    processingMetadata: { context: 'processor-v1' },
  }
  assert.deepEqual(tusUploadChoice(config, false), { metadata: config.metadata, identity: undefined })
  assert.deepEqual(tusUploadChoice(config, true), {
    metadata: { ...config.metadata, context: 'processor-v1' },
    identity: [['context', 'processor-v1']],
  })
  assert.deepEqual(tusUploadChoice({ ...config, processingMetadata: undefined }, true), tusUploadChoice(config, false))
  assert.deepEqual(tusUploadChoice({ ...config, processingRequired: true }, false), tusUploadChoice(config, true))
  assert.notDeepEqual(tusUploadChoice({ ...config, processingMetadata: { context: 'processor-v2' } }, true).identity,
    tusUploadChoice(config, true).identity)
  assert.equal(config.metadata.context, 'original')
})

test('resume fingerprints distinguish a changed final block at the same size', async () => {
  const unchangedPrefix = new Uint8Array(1 << 20)
  const original = new Blob([unchangedPrefix, new Uint8Array([1])])
  const changed = new Blob([unchangedPrefix, new Uint8Array([2])])
  const signal = new AbortController().signal
  const digest = await uploadFingerprint(original, signal)
  assert.equal(digest, await uploadFingerprint(original, signal))
  assert.notEqual(digest, await uploadFingerprint(changed, signal))
})

test('legacy resume verifies the selected file at the exact authorized server offset', async () => {
  const signal = new AbortController().signal
  const file = new Blob(['original data'])
  const sameSize = new Blob(['modified data'])
  const digest = await uploadFingerprint(file.slice(0, 8), signal)
  assert.ok(await matchesUploadPrefix(file, '8', '13', digest, signal))
  assert.ok(!await matchesUploadPrefix(sameSize, '8', '13', digest, signal))
  assert.ok(!await matchesUploadPrefix(file, '9', '13', digest, signal))
  assert.ok(!await matchesUploadPrefix(file, '8', '14', digest, signal))
  assert.ok(!await matchesUploadPrefix(file, '8', '13', undefined, signal))
})
