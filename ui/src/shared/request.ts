import type { FailureDetails } from './contracts.ts'
import { csrfOperation, laravelCSRFRejected } from './csrf.ts'
import { beginProgress } from './feedback.ts'
import { currentLocale, feedbackMessage } from './locale.ts'

export { csrfToken } from './csrf.ts'

export function rejectionNotice(status: number, headers?: Headers) {
  if (headers && laravelCSRFRejected(status, name => headers.get(name))) {
    return feedbackMessage('This page expired. Reload it before retrying.')
  }
  switch (status) {
    case 401: return feedbackMessage('Sign in to continue.')
    case 403: return feedbackMessage('Access denied.')
    case 404: return feedbackMessage('The record is no longer available.')
    case 419: return feedbackMessage('Your session expired. Sign in again before retrying.')
    default: return feedbackMessage('The operation could not be completed.')
  }
}

export async function requestJSON<T>(url: string, method: string, body: unknown, headers?: Record<string, string>, background?: AbortSignal) {
  const finish = background ? undefined : beginProgress()
  try {
    const csrf = csrfOperation(url, method)
    const form = body instanceof FormData || body instanceof URLSearchParams
    const payload = form ? body : JSON.stringify(body)
    const send = (credentials: typeof csrf.headers) => fetch(url, {
      method,
      ...(background && { signal: background }),
      redirect: credentials['X-Flint-Session-Binding'] ? 'error' : undefined,
      headers: {
        Accept: 'application/json',
        ...(!form && { 'Content-Type': 'application/json' }),
        'X-Flint-Locale': currentLocale.getState().language,
        ...headers,
        ...credentials,
      },
      body: payload,
    })
    let response = await send(csrf.headers)
    const recover = (response: Response) => !response.redirected
      ? csrf.recover(response.status, name => response.headers.get(name))
      : undefined
    const refreshed = recover(response)
    if (refreshed) {
      response = await send(refreshed)
      recover(response)
    }

    const dataPayload: unknown = response.headers.get('content-type')?.includes('application/json')
      ? await response.json().catch(() => undefined)
      : undefined
    const data = (dataPayload && typeof dataPayload === 'object' && !Array.isArray(dataPayload) ? dataPayload : {}) as Partial<T> & FailureDetails & { notification?: unknown }
    if (laravelCSRFRejected(response.status, name => response.headers.get(name))) {
      data.notification = rejectionNotice(response.status, response.headers)
    }
    if (response.status >= 500) data.requestId ??= response.headers.get('X-Request-Id') ?? undefined
    return { response, data }
  } finally {
    finish?.()
  }
}
