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
  proposalsUrl?: string
  back: string
  backLabel: string
}

export interface MCPResourceOption {
  key: string
  list?: string[]
  detail?: string[]
  filters?: string[]
  sorts?: string[]
  proposeCreate?: string[]
  proposeUpdate?: string[]
  createRequires?: string[]
}

export interface MCPConsent {
  resources: string[]
  proposeCreate: string[]
  proposeUpdate: string[]
}

export interface MCPResourcesProps {
  options: MCPResourceOption[]
  state: MCPConsent & { busy: boolean }
  select: (kind: keyof MCPConsent, key: string, checked: boolean) => void
}

export function emptyConsent(): MCPConsent {
  return { resources: [], proposeCreate: [], proposeUpdate: [] }
}

export function missingReads(item: MCPResourceOption, resources: string[]) {
  return (item.createRequires ?? []).filter(key => !resources.includes(key))
}

// Both personal keys and OAuth clients need explicit consent for each operation.
// Removing a required read clears dependent grants, even if it is later reselected.
export function selectConsent(options: MCPResourceOption[], current: MCPConsent,
  kind: keyof MCPConsent, key: string, checked: boolean): MCPConsent {
  const selected = checked ? [...current[kind], key] : current[kind].filter(value => value !== key)
  const next = { ...current, [kind]: selected }
  const resources = options.filter(item => next.resources.includes(item.key))
  return {
    resources: resources.map(item => item.key),
    proposeCreate: resources.filter(item => item.proposeCreate?.length && next.proposeCreate.includes(item.key) &&
      !missingReads(item, next.resources).length).map(item => item.key),
    proposeUpdate: resources.filter(item => item.proposeUpdate?.length && next.proposeUpdate.includes(item.key)).map(item => item.key),
  }
}

export function grantSummary(grant?: Record<string, string[]>) {
  return Object.entries(grant ?? {}).map(([resource, fields]) => `${resource} (${fields.join(', ')})`).join(' · ')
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
