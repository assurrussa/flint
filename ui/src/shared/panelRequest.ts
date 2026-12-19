import { panelBasePath } from './panelPath.ts'
import { sendJSON } from './request.ts'

export interface PanelRequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  signal?: AbortSignal
  /** Request validation alone on a route that explicitly supports it. */
  precognition?: true | readonly string[]
}

// Resolve exactly once, before reading any session headers. Never follow a
// redirect out of this boundary, even to another path on the same origin.
function panelTarget(input: string) {
  const source = new URL(window.location.href)
  const target = new URL(input, source)
  const base = panelBasePath()
  const inside = (path: string) => base === '/' || path === base || path.startsWith(base + '/')
  if (!input || !inside(source.pathname) || !inside(target.pathname) || source.origin !== target.origin ||
      !['https:', 'http:'].includes(target.protocol) || target.username || target.password ||
      /[\\\u0000-\u001f]/.test(input) || /%(?:2f|5c|25|00)/i.test(target.pathname)) {
    throw new TypeError('Expected a URL inside the current Flint panel')
  }
  return target.href
}

/** Send a JSON request to a server-provided panel URL. Check response.ok before using data. */
export async function panelRequest<T = unknown>(url: string, options: PanelRequestOptions = {}) {
  const { method = 'GET', body, signal } = options
  let headers: Record<string, string> | undefined
  if (options.precognition) {
    if (method === 'GET' || method === 'DELETE') throw new TypeError('Live validation requires POST, PUT or PATCH')
    headers = { Precognition: 'true' }
    if (options.precognition !== true && options.precognition.length) {
      headers['Precognition-Validate-Only'] = options.precognition.join(',')
    }
  }
  const { response, payload } = await sendJSON(panelTarget(url), method, body, headers, signal, true)
  return { response, data: payload as T }
}

export interface PanelRequestResult<T> {
  response: Response
  data: T
  ok: boolean
  status: number
}

export interface PanelRequestState<T> {
  data: T | undefined
  status: number | undefined
  loading: boolean
  error: string
}

/** One owner per hook. A transport can still finish after cancellation. */
export function createPanelRequest<T>(update: (change: Partial<PanelRequestState<T>>) => void) {
  let pending: { controller: AbortController, detach: () => void } | undefined

  function cancel(reason?: unknown) {
    const previous = pending
    pending = undefined
    previous?.detach()
    previous?.controller.abort(reason)
  }

  function abort() {
    cancel()
    update({ loading: false })
  }

  function reset() {
    cancel()
    update({ loading: false, data: undefined, status: undefined, error: '' })
  }

  async function execute(url: string, options: PanelRequestOptions = {}): Promise<PanelRequestResult<T> | undefined> {
    cancel()
    const { signal } = options
    if (signal?.aborted) {
      update({ loading: false, error: '' })
      return
    }
    const controller = new AbortController()
    const onAbort = () => {
      cancel(signal?.reason)
      update({ loading: false })
    }
    const detach = () => signal?.removeEventListener('abort', onAbort)
    pending = { controller, detach }
    signal?.addEventListener('abort', onAbort, { once: true })
    update({ loading: true, error: '' })
    try {
      const { response, data } = await panelRequest<T>(url, { ...options, signal: controller.signal })
      if (controller.signal.aborted) return
      const { status, ok } = response
      update({ loading: false, data, status, error: ok ? '' : `Request failed with status ${status}` })
      return { response, data, ok, status }
    } catch (err) {
      if (controller.signal.aborted) return
      update({ loading: false, error: err instanceof Error && err.message ? err.message : 'Request failed' })
    } finally {
      if (pending?.controller === controller) {
        pending = undefined
        detach()
      }
    }
  }

  return { execute, abort, reset }
}
