import type { Router } from '@inertiajs/core'

import type { Localized } from './contracts.ts'
import { readNotification } from './feedback.ts'
import { rejectionNotice, requestJSON } from './request.ts'

export interface MCPSettings {
  canIssue: boolean
  codeLabel?: string
  codeLabels?: Localized
  sendCodeUrl?: string
  issueUrl: string
  pageSize: number
  previousUrl?: string
  nextUrl?: string
  back: string
  backLabel: string
}

export interface ReadResource {
  key: string
  list?: string[]
  detail?: string[]
  filters?: string[]
  sorts?: string[]
}

type Feedback = { busy?: boolean, error?: string, notice?: string }

// Both kinds of access require the same fresh account verification. Keep
// credentials in uncontrolled fields and abort outstanding requests on exit.
export function mcpRequests<R extends { ok?: boolean }>(
  router: Pick<Router, 'on'>, update: (change: Feedback) => void, close: () => void, uncertain: string,
) {
  let pending: AbortController | undefined
  async function post(url: string, body: object, success: (result: Partial<R>) => void) {
    if (pending) return
    pending = new AbortController()
    const { signal } = pending
    update({ busy: true, error: '', notice: '' })
    try {
      const { response, data } = await requestJSON<R>(url, 'POST', body, {}, signal)
      if (signal.aborted) return
      if (response.ok && !response.redirected) success(data)
      else update({ error: typeof data.notification === 'string' ? data.notification :
        readNotification(data.notification)?.message ?? rejectionNotice(response.status, response.headers)?.message ?? uncertain })
    } catch {
      if (!signal.aborted) update({ error: uncertain })
    } finally {
      if (!signal.aborted) {
        pending = undefined
        update({ busy: false })
      }
    }
  }
  return {
    post,
    abort() {
      pending?.abort()
      pending = undefined
    },
    start() {
      const off = router.on('navigate', close)
      window.addEventListener('pagehide', close)
      return () => {
        window.removeEventListener('pagehide', close)
        off()
        close()
      }
    },
    sendCode(form: HTMLFormElement, url: string) {
      const password = form.elements.namedItem('current')
      if (!(password instanceof HTMLInputElement) || !password.reportValidity()) return
      return post(url, { current: password.value }, data => {
        if (!data.ok) return update({ error: uncertain })
        update({ notice: 'Check your email for a verification code.' })
      })
    },
  }
}
