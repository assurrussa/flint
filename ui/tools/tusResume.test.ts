import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { defaultOptions } from 'tus-js-client'
import type { HttpRequest } from 'tus-js-client'
import { uploadFingerprint, uploadTus } from '../src/shared/tusUpload.ts'

const scenarios = [
  {
    name: 'automatic processing resumes the original after the preferred session expires',
    automatic: true, previousIdentity: null, resumeMetadata: undefined,
  },
  {
    name: 'opted-in processing resumes an upload admitted by the legacy strategy',
    automatic: false, previousIdentity: [['context', 'compress']], resumeMetadata: { context: 'compress' },
  },
]

for (const scenario of scenarios) {
  test(scenario.name, t => verifyResume(t, scenario))
}

async function verifyResume(t: TestContext, scenario: (typeof scenarios)[number]) {
  const origin = 'https://flint.test'
  const endpoint = '/admin/media/tus'
  const statusUrl = '/admin/media/tus-status'
  const file = new File(['video bytes'], 'clip.mp4', { type: 'video/mp4' })
  const signal = new AbortController().signal
  const digest = await uploadFingerprint(file, signal)
  const config = {
    endpoint, statusUrl, chunkSize: 32, metadata: { context: 'original' },
    processingMetadata: { flint_media_process: 'true' }, processingRequired: scenario.automatic,
    processingResumeMetadata: scenario.resumeMetadata,
  }
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location: { href: origin + '/admin/articles/1/edit' } } })
  t.after(() => Reflect.deleteProperty(globalThis, 'window'))
  const storageKey = (identity: string[][] | null) =>
    JSON.stringify(['flint-tus-sha256-blocks-v1', 'article:1', origin + endpoint, file.name, file.size, digest, identity])
  const uploads = new Map([
    [storageKey([['flint_media_process', 'true']]), 'expired'],
    [storageKey(scenario.previousIdentity), 'original'],
  ])
  t.mock.method(defaultOptions.urlStorage, 'findUploadsByFingerprint', async key => {
    const id = uploads.get(key)
    return id ? [{ uploadUrl: origin + endpoint + '/' + id, urlStorageKey: id }] : []
  })
  const remove = t.mock.method(defaultOptions.urlStorage, 'removeUpload', async () => {})
  t.mock.method(defaultOptions.fileReader, 'openFile', async () => ({
    size: file.size,
    slice: async (start: number, end: number) => ({ value: await file.slice(start, end).arrayBuffer(), done: start >= file.size }),
    close() {},
  }))
  const requests: string[] = []
  t.mock.method(defaultOptions.httpStack, 'createRequest', (method: string, url: string): HttpRequest => {
    const path = new URL(url).pathname
    const headers = new Headers()
    return {
      getMethod: () => method, getURL: () => url,
      setHeader: (name, value) => headers.set(name, value), getHeader: name => headers.get(name) ?? undefined,
      setProgressHandler() {}, abort: async () => {}, getUnderlyingObject() {},
      async send(body: ArrayBuffer | null) {
        requests.push(`${method} ${path}`)
        assert.equal(headers.get('X-Flint-Upload-Fingerprint'), digest)
        const reply = new Headers()
        let status = 404
        if (path === `${endpoint}/original`) {
          if (method === 'HEAD') {
            status = 200
            reply.set('Upload-Length', String(file.size))
            reply.set('Upload-Offset', '4')
          } else {
            assert.equal(method, 'PATCH')
            assert.equal(headers.get('Upload-Offset'), '4')
            assert.equal(new TextDecoder().decode(body!), 'o bytes')
            status = 204
            reply.set('Upload-Offset', String(file.size))
          }
        }
        return { getStatus: () => status, getHeader: name => reply.get(name) ?? undefined, getBody: () => '', getUnderlyingObject() {} }
      },
    }
  })
  const fetchStatus = t.mock.method(globalThis, 'fetch', async (input: string) => {
    if (new URL(input, origin).pathname === `${endpoint}/original/complete`) return Response.json({ file: { id: 'original' } })
    assert.equal(input, origin + statusUrl)
    return Response.json({ ready: true })
  })

  assert.equal(await uploadTus(file, 'article:1', config, signal, () => {}, !scenario.automatic), 'original')
  assert.deepEqual(requests, [`HEAD ${endpoint}/expired`, `HEAD ${endpoint}/original`, `PATCH ${endpoint}/original`])
  assert.equal(fetchStatus.mock.callCount(), 2)
  assert.deepEqual(remove.mock.calls.map(call => call.arguments[0]), ['expired', 'original'])
}
