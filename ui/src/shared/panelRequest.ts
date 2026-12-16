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
