import { Upload } from 'tus-js-client'
import type { TusClient } from './contracts.ts'
import { csrfOperation } from './csrf.ts'
import { panelURL } from './panelPath.ts'
import { receiptWake } from './tusWake.ts'
import { watchUploadHints } from './tusRealtime.ts'

export type UploadStep = 'uploading' | 'finalizing' | 'ready' | 'failed'
export type MediaProcessingStatus = { state: 'pending' | 'ready' | 'failed', copyUrl?: string }
export type UploadStatus = { name: string, step: UploadStep, percent: number, receipt?: string, processing?: MediaProcessingStatus }

const waits = [0, 500, 1_000, 2_000, 3_000, 4_000]
const statusDelays = [1_000, 1_000, 1_000, 1_000, 2_000, 4_000, 8_000, 10_000]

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

async function post(url: string, signal: AbortSignal, body?: unknown) {
  const csrf = csrfOperation(url)
  const headers: Record<string, string> = { Accept: 'application/json', 'Tus-Resumable': '1.0.0' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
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

export function tusUploadChoice(config: TusClient, processing: boolean) {
  const options = processing ? config.processingMetadata : undefined
  return {
    metadata: { ...config.metadata, ...options },
    // The original-only path keeps its existing fingerprint. The optional
    // mode must not resume a session created using a different choice.
    identity: options ? Object.entries(options).sort(([a], [b]) => a.localeCompare(b)) : undefined,
  }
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
  const client = new Upload(file, {
    endpoint: endpoint.href,
    metadata: { ...choice.metadata, filename: file.name, filetype: file.type },
    chunkSize: config.chunkSize,
    retryDelays: waits,
    fingerprint: async () => JSON.stringify(['flint-tus', target, endpoint.href, file.name, file.size, file.lastModified, ...(choice.identity ? [choice.identity] : [])]),
    onProgress(bytes, total) {
      if (!signal.aborted) show({ name: file.name, step: 'uploading', percent: Math.floor(100 * bytes / total) })
    },
    onBeforeRequest(request) {
      signal.throwIfAborted()
      const url = tusPath(base, request.getURL(), config.endpoint, true)
      const credentials = csrfOperation(url.href, request.getMethod())
      for (const [key, value] of Object.entries(credentials.headers)) request.setHeader(key, value)
    },
    onShouldRetry(error) {
      const status = error.originalResponse?.getStatus()
      return !signal.aborted && (!status || status === 409 || status === 423 || status === 429 || status >= 500)
    },
  })
  const previous = (await client.findPreviousUploads()).find(upload => {
    if (!upload.uploadUrl) return false
    try { tusPath(base, upload.uploadUrl, config.endpoint); return true } catch { return false }
  })
  if (previous) client.resumeFromPreviousUpload(previous)
  signal.throwIfAborted()
  await new Promise<void>((resolve, reject) => {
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

  signal.throwIfAborted()
  if (!client.url) throw new Error('Missing upload location.')
  show({ name: file.name, step: 'finalizing', percent: 100 })
  const completeURL = tusPath(base, client.url, config.endpoint).pathname.replace(/\/$/, '') + '/complete'
  const result = await post(completeURL, signal)
  if (!result.ok) throw new Error('The upload could not be finalized.')
  const data = await result.json() as { file?: { id?: unknown } }
  const receipt = receiptID(data.file?.id)
  const wake = receiptWake(wait)
  const live = config.live
  const stopWatching = live ? watchUploadHints(base, live, panelURL('/broadcasting/auth'), signal, wake.notify, csrfOperation) : undefined
  try {
    await waitForTusReceipt(() => post(statusURL.href, signal, { receipt }), signal, live ? wake.pause : wait)
    return receipt
  } finally {
    stopWatching?.()
  }
}

// The socket carries only an invalidation hint. The authorized read supplies
// the status, and a quiet socket never disables polling.
export async function watchMediaProcessing(
  config: TusClient, signal: AbortSignal, show: (status: MediaProcessingStatus) => void, receipt?: string,
) {
  if (!config.processingMetadata || signal.aborted) return
  const base = new URL(window.location.href)
  const statusURL = new URL(config.statusUrl, base)
  if (statusURL.origin !== base.origin || statusURL.username || statusURL.password) return
  const wake = receiptWake(wait)
  const stop = config.live ? watchUploadHints(base, config.live, panelURL('/broadcasting/auth'), signal, wake.notify, csrfOperation) : undefined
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
      const bundle: MediaProcessingStatus = { state: processing }
      if (!receipt && processing === 'ready' && typeof copyUrl === 'string') {
        const copy = new URL(copyUrl, base)
        if (copy.origin === base.origin && !copy.username && !copy.password && !copy.hash &&
          copy.pathname === statusURL.pathname.replace(/\/tus-status$/, '') && copy.search === '?variant=processed') {
          bundle.copyUrl = copy.pathname + copy.search
        }
      }
      show(bundle)
      if (processing !== 'pending') return
      await wake.pause(signal, delay)
      delay = Math.min(delay * 2, 10_000)
    }
  } catch {
    // Leaving the editor is normal. A failed status read never blocks Save.
  } finally {
    stop?.()
  }
}
