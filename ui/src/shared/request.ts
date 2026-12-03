import type { FailureDetails } from './contracts.ts'
import { beginProgress } from './feedback.ts'

export function csrfToken() {
  return document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''
}

export async function requestJSON<T>(url: string, method: string, body: unknown) {
  const finish = beginProgress()
  try {
    const response = await fetch(url, {
      method,
      headers: {
        Accept: 'application/json',
        'Content-Type': 'application/json',
        'X-CSRF-TOKEN': csrfToken(),
      },
      body: JSON.stringify(body),
    })
    const payload: unknown = response.headers.get('content-type')?.includes('application/json')
      ? await response.json().catch(() => undefined)
      : undefined
    const data = (payload && typeof payload === 'object' && !Array.isArray(payload) ? payload : {}) as Partial<T> & FailureDetails
    if (response.status >= 500) data.requestId ??= response.headers.get('X-Request-Id') ?? undefined
    return { response, data }
  } finally {
    finish()
  }
}
