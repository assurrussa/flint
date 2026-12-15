import { panelBasePath } from './panelPath.ts'
import { sendJSON } from './request.ts'

export interface PanelRequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
  signal?: AbortSignal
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
  const { response, payload } = await sendJSON(panelTarget(url), method, body, undefined, signal, true)
  return { response, data: payload as T }
}
