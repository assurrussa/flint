import type { RequestPayload, Router } from '@inertiajs/core'
import { csrfOperation, laravelCSRFRejected } from './csrf.ts'

export interface NotificationRow {
  id: string
  title: string
  required: boolean
  options: Array<{ value: string; label: string; selected: boolean; unavailable: boolean }>
}

export interface NotificationPreferencesScreen {
  rows: NotificationRow[]
  action: string
  back: string
  backLabel?: string
  testAction: string
  canTest: boolean
}

export function notificationFeedback(value: unknown) {
  if (value === 'saved') return 'Preference saved.'
  if (value === 'accepted') return 'The channel accepted the test. Check your Telegram.'
  return ''
}

export function selectedNotificationChannel(row: NotificationRow) {
  return row.options.find(option => option.selected)?.value ?? ''
}

export function postNotificationPreference(
  router: Pick<Router, 'post'>, form: HTMLFormElement, failure: (message: string) => void,
  start: () => void, done: () => void,
) {
  const action = form.action
  const body = new URLSearchParams()
  new FormData(form).forEach((value, key) => {
    if (typeof value === 'string') body.append(key, value)
  })
  const csrf = csrfOperation(action)
  function send(credentials: typeof csrf.headers) {
    let retry: typeof csrf.headers | undefined
    // Inertia's XHR client accepts URLSearchParams as a raw body, although
    // Router's payload type describes only its object and multipart inputs.
    router.post(action, body as unknown as RequestPayload, {
      headers: { 'Content-Type': 'application/x-www-form-urlencoded', ...credentials },
      preserveScroll: true,
      onStart: start,
      onHttpException(response) {
        const header = (name: string) => response.headers[name.toLowerCase()]
        retry = csrf.recover(response.status, header)
        if (retry || header('X-Flint-CSRF-Recovery') === 'session-changed') return false
        if (response.status === 419) {
          failure('Your session expired. Sign in again before retrying.')
          return false
        }
        if (laravelCSRFRejected(response.status, header)) {
          failure('This page expired. Reload it before retrying.')
          return false
        }
        if (response.status === 422) {
          failure('This option is no longer available. Reload the page and choose again.')
          return false
        }
        if (response.status === 429) {
          failure('A test was already requested. Try again in a minute.')
          return false
        }
      },
      onFinish() {
        done()
        if (retry) send(retry)
      },
    })
  }
  send(csrf.headers)
}
