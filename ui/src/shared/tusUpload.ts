import { defaultOptions, Upload } from 'tus-js-client'
import type { TusClient } from './contracts.ts'
import { csrfOperation } from './csrf.ts'
import { panelURL } from './panelPath.ts'
import { receiptWake } from './tusWake.ts'
import { watchUploadHints, type UploadUpdates } from './tusRealtime.ts'

export type UploadStep = 'uploading' | 'finalizing' | 'ready' | 'failed'
export type MediaProcessingStatus = { state: 'pending' | 'ready' | 'failed', copyUrl?: string, updates?: UploadUpdates }
export type UploadStatus = { name: string, step: UploadStep, percent: number, receipt?: string, processing?: MediaProcessingStatus, updates?: UploadUpdates }

const waits = [0, 500, 1_000, 2_000, 3_000, 4_000]
const statusDelays = [1_000, 1_000, 1_000, 1_000, 2_000, 4_000, 8_000, 10_000]
const prefixHeader = 'X-Flint-Upload-Prefix'

// Hash every byte without allocating a second copy of a video. Block boundaries
// are fixed and independent of TUS chunk size, which may vary by deployment.
export async function uploadFingerprint(file: Blob, signal: AbortSignal) {
  const crypto = globalThis.crypto?.subtle
  if (!crypto) throw new Error('Resumable uploads require a secure browser context.')
  const blockSize = 1 << 20
  const blockHashes = new Uint8Array(32 * Math.ceil(file.size / blockSize))
  for (let offset = 0; offset < file.size; offset += blockSize) {
    signal.throwIfAborted()
    const bytes = await file.slice(offset, offset + blockSize).arrayBuffer()
    blockHashes.set(new Uint8Array(await crypto.digest('SHA-256', bytes)), 32 * offset / blockSize)
  }
  signal.throwIfAborted()
  const digest = new Uint8Array(await crypto.digest('SHA-256', blockHashes))
  return Array.from(digest, byte => byte.toString(16).padStart(2, '0')).join('')
}

export function tusPath(base: URL, value: string, collection: string, allowCollection = false) {
  const endpoint = new URL(collection, base)
  const target = new URL(value, base)
  const path = endpoint.pathname.replace(/\/$/, '')
  if (endpoint.origin !== base.origin || target.origin !== base.origin ||
      target.username || target.password || target.search || target.hash ||
      !(target.pathname.startsWith(path + '/') || allowCollection && target.pathname === path)) {
    throw new Error('Invalid upload URL.')
  }
  return target
}

function wait(signal: AbortSignal, ms: number) {
  return new Promise<void>((resolve, reject) => {
    signal.throwIfAborted()
    const timer = setTimeout(() => { signal.removeEventListener('abort', abort); resolve() }, ms)
    function abort() { clearTimeout(timer); reject(signal.reason) }
    signal.addEventListener('abort', abort, { once: true })
  })
}

export async function waitForTusReceipt(
  status: () => Promise<Response>, signal: AbortSignal, pause = wait,
) {
  let delayIndex = 0
  for (;;) {
    signal.throwIfAborted()
    const response = await status()
    signal.throwIfAborted()
    if (response.status === 200 && (await response.json() as { ready?: boolean }).ready === true) {
      signal.throwIfAborted()
      return
    }
    if (response.status !== 202) throw new Error('The upload is not available.')
    await pause(signal, statusDelays[delayIndex]!)
    delayIndex = Math.min(delayIndex + 1, statusDelays.length - 1)
  }
}

async function post(url: string, signal: AbortSignal, body?: unknown, fingerprint?: string) {
  const csrf = csrfOperation(url)
  const headers: Record<string, string> = { Accept: 'application/json', 'Tus-Resumable': '1.0.0' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (fingerprint) headers['X-Flint-Upload-Fingerprint'] = fingerprint
  const send = (credentials: Record<string, string>) => fetch(url, {
    method: 'POST', headers: { ...headers, ...credentials }, body: body === undefined ? undefined : JSON.stringify(body),
    signal, redirect: 'error', credentials: 'same-origin',
  })
  let response = await send(csrf.headers)
  const refreshed = csrf.recover(response.status, name => response.headers.get(name), () => !signal.aborted)
  if (refreshed) response = await send(refreshed)
  return response
}

function receiptID(value: unknown) {
  const receipt = typeof value === 'number' && Number.isSafeInteger(value) && value > 0 ? String(value) : value
  if (typeof receipt !== 'string' || !/^[A-Za-z0-9_-]{1,128}$/.test(receipt)) throw new Error('Invalid upload receipt.')
  return receipt
}

function processingIdentity(options?: Record<string, string>) {
  return options ? Object.entries(options).sort(([a], [b]) => a.localeCompare(b)) : undefined
}

export function tusUploadChoice(config: TusClient, processing: boolean) {
  const options = processing || config.processingRequired ? config.processingMetadata : undefined
  return {
    metadata: { ...config.metadata, ...options },
    // Compression and original-only uploads have distinct resumable sessions.
    identity: processingIdentity(options),
  }
}

export async function matchesUploadPrefix(file: Blob, offset: string | undefined, length: string | undefined, digest: string | undefined, signal: AbortSignal) {
  const bytes = Number(offset)
  return offset !== undefined && /^\d+$/.test(offset) && Number.isSafeInteger(bytes) &&
    bytes <= file.size && length === String(file.size) && !!digest &&
    await uploadFingerprint(file.slice(0, bytes), signal) === digest
}

function sendTusChunks(client: Upload, signal: AbortSignal) {
  signal.throwIfAborted()
  return new Promise<void>((resolve, reject) => {
    function abort() { void client.abort().catch(() => {}); reject(signal.reason) }
    function done(err?: Error) {
      signal.removeEventListener('abort', abort)
      if (err) reject(err)
      else resolve()
    }
    client.options.onSuccess = () => done()
    client.options.onError = done
    signal.addEventListener('abort', abort, { once: true })
    client.start()
  })
}

export async function uploadTus(
  file: File, target: string, config: TusClient, signal: AbortSignal, show: (status: UploadStatus) => void, processing = false,
) {
  signal.throwIfAborted()
  const base = new URL(window.location.href)
  const endpoint = tusPath(base, config.endpoint, config.endpoint, true)
  const statusURL = new URL(config.statusUrl, base)
  if (statusURL.origin !== base.origin || statusURL.username || statusURL.password) throw new Error('Invalid upload status URL.')
  const choice = tusUploadChoice(config, processing)
  const digest = await uploadFingerprint(file, signal)
  const identities = [choice.identity]
  if (choice.identity && config.processingResumeMetadata) {
    identities.push(processingIdentity(config.processingResumeMetadata))
  }
  // Changing policy must not force an already-admitted original to start over.
  if (config.processingRequired && choice.identity) identities.push(undefined)
  const fingerprints = identities.map(identity =>
    JSON.stringify(['flint-tus-sha256-blocks-v1', target, endpoint.href, file.name, file.size, digest, identity]))
  const legacyFingerprints = identities.map(identity =>
    JSON.stringify(['flint-tus', target, endpoint.href, file.name, file.size, file.lastModified, ...(identity ? [identity] : [])]))
  const urlStorage = defaultOptions.urlStorage
  async function findPrevious(keys: string[]) {
    const stored = await Promise.all(keys.map(key => urlStorage.findUploadsByFingerprint(key)))
    return stored.flatMap(uploads => {
      const found = uploads.find(upload => {
        if (!upload.uploadUrl) return false
        try { tusPath(base, upload.uploadUrl, config.endpoint); return true } catch { return false }
      })
      return found ? [found] : []
    })
  }
  const previous = await findPrevious(fingerprints)
  const [legacy] = previous.length ? [] : await findPrevious(legacyFingerprints)
  const legacyURL = legacy?.uploadUrl ? tusPath(base, legacy.uploadUrl, config.endpoint).href : undefined
  let tryNext = false
  const createClient = (fallbackFrom?: (typeof previous)[number]) => new Upload(file, {
    endpoint: endpoint.href,
    metadata: { ...choice.metadata, filename: file.name, filetype: file.type },
    chunkSize: config.chunkSize,
    retryDelays: waits,
    fingerprint: async () => fingerprints[0]!,
    onProgress(bytes, total) {
      if (!signal.aborted) show({ name: file.name, step: 'uploading', percent: Math.floor(100 * bytes / total) })
    },
    onBeforeRequest(request) {
      signal.throwIfAborted()
      const url = tusPath(base, request.getURL(), config.endpoint, true)
      const credentials = csrfOperation(url.href, request.getMethod())
      for (const [key, value] of Object.entries(credentials.headers)) request.setHeader(key, value)
      request.setHeader('X-Flint-Upload-Fingerprint', digest)
      if (request.getMethod() === 'HEAD' && url.href === legacyURL) request.setHeader(prefixHeader, '1')
    },
    async onAfterResponse(request, response) {
      const status = response.getStatus()
      if (fallbackFrom && request.getMethod() === 'HEAD' && (status === 404 || status === 410)) {
        // tus-js-client otherwise creates a fresh upload after this HEAD.
        // Try the other stored strategy before starting from byte zero.
        await urlStorage.removeUpload(fallbackFrom.urlStorageKey).catch(() => {})
        tryNext = true
        throw new Error('The saved upload is no longer available.')
      }
      if (request.getHeader(prefixHeader) !== '1' || Math.floor(status / 100) !== 2) return
      // Check the offset in the HEAD used by tus-js-client before it sends
      // any PATCH. If another tab advances it, TUS rejects the stale offset.
      if (await matchesUploadPrefix(file, response.getHeader('Upload-Offset'), response.getHeader('Upload-Length'),
        response.getHeader(prefixHeader), signal)) return
      tryNext = true
      throw new Error('The selected file does not match the saved upload.')
    },
    onShouldRetry(error) {
      const status = error.originalResponse?.getStatus()
      return !tryNext && !signal.aborted && (!status || status === 409 || status === 423 || status === 429 || status >= 500)
    },
  })

  async function send() {
    const candidates = previous.length ? previous : [legacy]
    for (const [index, candidate] of candidates.entries()) {
      const client = createClient(index < candidates.length - 1 ? candidate : undefined)
      if (candidate) client.resumeFromPreviousUpload(candidate)
      try {
        await sendTusChunks(client, signal)
        return client
      } catch (err) {
        if (!tryNext) throw err
        tryNext = false
      }
    }
    const client = createClient()
    await sendTusChunks(client, signal)
    return client
  }

  const client = await send()
  signal.throwIfAborted()
  if (!client.url) throw new Error('Missing upload location.')
  show({ name: file.name, step: 'finalizing', percent: 100 })
  const completeURL = tusPath(base, client.url, config.endpoint).pathname.replace(/\/$/, '') + '/complete'
  const result = await post(completeURL, signal, undefined, digest)
  if (!result.ok) throw new Error('The upload could not be finalized.')
  const data = await result.json() as { file?: { id?: unknown } }
  const receipt = receiptID(data.file?.id)
  const wake = receiptWake(wait)
  const live = config.live
  const stopWatching = live ? watchUploadHints(base, live, panelURL('/broadcasting/auth'), signal, wake.notify, csrfOperation,
    updates => show({ name: file.name, step: 'finalizing', percent: 100, updates })) : undefined
  try {
    await waitForTusReceipt(() => post(statusURL.href, signal, { receipt }), signal, live ? wake.pause : wait)
    for (const key of [...fingerprints, ...legacyFingerprints]) {
      await urlStorage.findUploadsByFingerprint(key).then(uploads => Promise.all(uploads.filter(upload => upload.uploadUrl === client.url)
        .map(upload => urlStorage.removeUpload(upload.urlStorageKey)))).catch(() => {})
    }
    return receipt
  } finally {
    stopWatching?.()
  }
}

// The socket carries only an invalidation hint. The authorized read supplies
// the status, and a quiet socket never disables polling.
export async function watchMediaProcessing(
  config: Pick<TusClient, 'statusUrl' | 'live'> & { awaitingRetry?: boolean },
  signal: AbortSignal, show: (status: MediaProcessingStatus) => void, receipt?: string,
) {
  if (signal.aborted) return
  const base = new URL(window.location.href)
  const statusURL = new URL(config.statusUrl, base)
  if (statusURL.origin !== base.origin || statusURL.username || statusURL.password) return
  const wake = receiptWake(wait)
  let updates: UploadUpdates | undefined
  let pending = false
  let retryUntil = config.awaitingRetry ? Date.now() + 10_000 : 0
  const stop = config.live ? watchUploadHints(base, config.live, panelURL('/broadcasting/auth'), signal, wake.notify, csrfOperation,
    state => {
      updates = state
      if (pending) show({ state: 'pending', updates })
    }) : undefined
  try {
    let delay = 1000
    while (!signal.aborted) {
      const response = await post(statusURL.href, signal, receipt ? { receipt } : {}).catch(() => undefined)
      if (signal.aborted) return
      if (!response || response.status === 429 || response.status >= 500) {
        await wake.pause(signal, delay)
        delay = Math.min(delay * 2, 10_000)
        continue
      }
      if (!response.ok) return
      const { processing, copyUrl } = await response.json() as { processing?: unknown, copyUrl?: unknown }
      if (signal.aborted) return
      if (processing !== 'pending' && processing !== 'ready' && processing !== 'failed') return
      if (processing !== 'failed') retryUntil = 0
      // The retry POST queues a worker. Until it claims the retry, the old
      // attempt can still be the last failed state visible to this request.
      const retryStartsIn = processing === 'failed' ? retryUntil - Date.now() : 0
      const waitingForRetry = retryStartsIn > 0
      const bundle: MediaProcessingStatus = { state: waitingForRetry ? 'pending' : processing }
      if (!receipt && processing === 'ready' && typeof copyUrl === 'string') {
        const copy = new URL(copyUrl, base)
        if (copy.origin === base.origin && !copy.username && !copy.password && !copy.hash &&
          copy.pathname === statusURL.pathname.replace(/\/(?:tus|processing)-status$/, '') && copy.search === '?variant=processed') {
          bundle.copyUrl = copy.pathname + copy.search
        }
      }
      pending = bundle.state === 'pending'
      show(pending && updates ? { ...bundle, updates } : bundle)
      if (!pending) return
      await wake.pause(signal, waitingForRetry ? Math.min(delay, retryStartsIn) : delay)
      delay = Math.min(delay * 2, 10_000)
    }
  } catch {
    // Leaving the editor is normal. A failed status read never blocks Save.
  } finally {
    stop?.()
    if (pending && updates && !signal.aborted) show({ state: 'pending' })
  }
}
