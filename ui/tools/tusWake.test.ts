import assert from 'node:assert/strict'
import test from 'node:test'
import { uploadHintURLs } from '../src/shared/tusRealtime.ts'
import { receiptWake } from '../src/shared/tusWake.ts'
import { waitForTusReceipt } from '../src/shared/tusUpload.ts'

test('a socket hint interrupts backoff but never substitutes for receipt readiness', async () => {
  const controller = new AbortController()
  let read = 0
  let delays = 0
  const wake = receiptWake(async signal => {
    delays++
    await new Promise<void>((_, reject) => signal.addEventListener('abort', () => reject(signal.reason), { once: true }))
  })
  wake.notify()
  wake.notify() // coalesce hints received before the first read
  const ready = waitForTusReceipt(async () => {
    read++
    return read === 3 ? Response.json({ ready: true }) : new Response(null, { status: 202 })
  }, controller.signal, wake.pause)
  await new Promise<void>(resolve => setImmediate(resolve))
  assert.deepEqual([read, delays], [2, 1])
  wake.notify() // a live signal only allows the third authenticated read
  await ready
  assert.equal(read, 3)
})

test('socket hints do not cancel polling when the transport is quiet, but leaving does', async () => {
  const controller = new AbortController()
  let read = 0
  const offline = receiptWake(async (_signal, ms) => assert.equal(ms, 1000))
  await waitForTusReceipt(async () => ++read === 2 ? Response.json({ ready: true }) : new Response(null, { status: 202 }),
    controller.signal, offline.pause)
  const wake = receiptWake(async signal => {
    await new Promise<void>((_, reject) => signal.addEventListener('abort', () => reject(signal.reason), { once: true }))
  })
  const reason = new Error('left')
  const sleep = wake.pause(controller.signal, 10000)
  controller.abort(reason)
  await assert.rejects(sleep, err => err === reason)
})

test('private upload hints only authorize to a configured path on the current origin', () => {
  const base = new URL('https://flint.test/panel/demo-products/1/edit')
  const live = { key: 'demo-key', channel: 'flint-upload.0fde0160-6fe1-4885-8354-ec3c5581084a', authUrl: '/panel/broadcasting/auth', clientUrl: '/vendor/starter/upload-live.js?v=revision' }
  assert.equal(uploadHintURLs(base, live, live.authUrl)?.auth.href, 'https://flint.test/panel/broadcasting/auth')
  for (const authUrl of ['https://elsewhere.test/auth', '//elsewhere.test/x', '/\\elsewhere.test/x', '/auth?q=1', '/auth#x', '/panel/other']) {
    assert.equal(uploadHintURLs(base, { ...live, authUrl }, live.authUrl), undefined)
  }
  assert.equal(uploadHintURLs(base, { ...live, channel: 'public' }, live.authUrl), undefined)
  assert.equal(uploadHintURLs(base, { ...live, clientUrl: '//external.test/upload-live.js' }, live.authUrl), undefined)
  assert.equal(uploadHintURLs(base, live, live.authUrl)?.client.href, 'https://flint.test/vendor/starter/upload-live.js?v=revision')
  const nativeAsset = 'https://flint.test/vendor/starter/upload-live.js?id=revision'
  assert.equal(uploadHintURLs(base, { ...live, clientUrl: nativeAsset }, live.authUrl)?.client.href, nativeAsset)
  assert.equal(uploadHintURLs(base, { ...live, clientUrl: 'https://external.test/upload-live.js' }, live.authUrl), undefined)
  assert.equal(uploadHintURLs(base, { ...live, clientUrl: 'https://token@flint.test/upload-live.js' }, live.authUrl), undefined)
})
