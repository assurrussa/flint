import type { FailureDetails } from './contracts.ts'
import { beginProgress } from './feedback.ts'
import { currentLocale, feedbackMessage } from './locale.ts'

export function csrfToken() {
  return document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''
}

export function rejectionNotice(status: number) {
  switch (status) {
    case 401: return feedbackMessage('Sign in to continue.')
    case 403: return feedbackMessage('Access denied.')
    case 404: return feedbackMessage('The record is no longer available.')
    case 419: return feedbackMessage('Your session expired. Sign in again before retrying.')
    default: return feedbackMessage('The operation could not be completed.')
  }
}

export async function requestJSON<T>(url: string, method: string, body: unknown, headers?: Record<string, string>) {
  const finish = beginProgress()
  try {
    const response = await fetch(url, {
      method,
      headers: {
        Accept: 'application/json',
        'Content-Type': 'application/json',
        'X-CSRF-TOKEN': csrfToken(),
        'X-Flint-Locale': currentLocale.getState().language,
        ...headers,
      },
      body: JSON.stringify(body),
    })
    const payload: unknown = response.headers.get('content-type')?.includes('application/json')
      ? await response.json().catch(() => undefined)
      : undefined
    const data = (payload && typeof payload === 'object' && !Array.isArray(payload) ? payload : {}) as Partial<T> & FailureDetails & { notification?: unknown }
    if (response.status >= 500) data.requestId ??= response.headers.get('X-Request-Id') ?? undefined
    return { response, data }
  } finally {
    finish()
  }
}
