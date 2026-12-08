import type { RequestPayload, Router } from '@inertiajs/core'
import { csrfToken, laravelCSRFRejected } from './csrf.ts'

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
  router: Pick<Router, 'post'>, form: HTMLFormElement, failure: (message: string) => void, done: () => void,
) {
  const body = new URLSearchParams()
  new FormData(form).forEach((value, key) => {
    if (typeof value === 'string') body.append(key, value)
  })
  // Inertia's XHR client accepts URLSearchParams as a raw body, although
  // Router's payload type describes only its object and multipart inputs.
  router.post(form.action, body as unknown as RequestPayload, {
    headers: {
      'Content-Type': 'application/x-www-form-urlencoded',
      'X-CSRF-TOKEN': csrfToken(),
    },
    preserveScroll: true,
    onHttpException(response) {
      if (laravelCSRFRejected(response.status, name => response.headers[name.toLowerCase()])) {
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
    onFinish: done,
  })
}
