import type { Router } from '@inertiajs/core'

import type { Localized } from './contracts.ts'
import { readNotification } from './feedback.ts'
import { monitorTime } from './monitor.ts'
import { rejectionNotice, requestJSON } from './request.ts'

export interface GrantLifetime {
  defaultDays: number
  maxDays: number
}

export function grantPresets(policy: GrantLifetime) {
  return [1, 7, 30, 90].filter(days => days <= policy.maxDays)
}

export function grantExpiry(value: string, policy: GrantLifetime, language: string) {
  const days = Number(value)
  if (!Number.isInteger(days) || days < 1 || days > policy.maxDays) return ''
  return monitorTime(new Date(Date.now() + days * 86400000).toISOString(), true, language)
}

export interface MCPSettings {
  lifetime?: GrantLifetime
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
  requiredCreate?: string[]
  directCreate?: string[]
  directUpdate?: string[]
  bulkUpdate?: string[]
  queueUpdate?: string[]
  summary?: string[]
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
  summary: string[]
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
  return { resources: [], summary: [], proposeCreate: [], proposeUpdate: [] }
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
    summary: resources.filter(item => item.summary?.length && next.summary.includes(item.key)).map(item => item.key),
    proposeCreate: resources.filter(item => item.proposeCreate?.length && next.proposeCreate.includes(item.key) &&
      !missingReads(item, next.resources).length).map(item => item.key),
    proposeUpdate: resources.filter(item => item.proposeUpdate?.length && next.proposeUpdate.includes(item.key)).map(item => item.key),
  }
}

export interface MCPExtraGrants {
  directCreate?: Record<string, string[]>
  summary?: Record<string, string[]>
  directUpdate?: Record<string, string[]>
  bulkUpdate?: Record<string, string[]>
  queueUpdate?: Record<string, string[]>
}

export function operationSummaries(grant: MCPExtraGrants) {
  return {
    summary: grantSummary(grant.summary), directCreate: grantSummary(grant.directCreate), direct: grantSummary(grant.directUpdate),
    bulk: grantSummary(grant.bulkUpdate), queue: grantSummary(grant.queueUpdate),
  }
}

// All modes start at confirmation. Direct writes and background batches need
// an independent user choice. Never serialize a disabled or hidden field.
export function fieldConsent(input: FormData, options: MCPResourceOption[], selected: string[], creates: string[] = []) {
  const grants: MCPExtraGrants & { updateFields?: Record<string, string[]>, createFields?: Record<string, string[]> } = {}
  for (const option of options) {
    const key = option.key
    const name = (field: string, kind: string) => JSON.stringify([key, field, kind])
    const inputs = option.proposeCreate ?? []
    if (creates.includes(key) && inputs.some(field => input.has(name(field, 'create')))) {
      const values = inputs.filter(field => ['review', 'direct'].includes(String(input.get(name(field, 'create')))))
      if (!values.length || option.requiredCreate?.some(field => !values.includes(field))) return null
      const direct = values.filter(field => input.get(name(field, 'create')) === 'direct' && option.directCreate?.includes(field))
      grants.createFields = { ...grants.createFields, [key]: values }
      if (direct.length) grants.directCreate = { ...grants.directCreate, [key]: direct }
    }
    if (!selected.includes(key)) continue
    const fields = option.proposeUpdate ?? []
    // Older custom clients do not render per-field controls.
    if (!fields.some(field => input.has(name(field, 'mode')))) continue
    const updates = fields.filter(field => ['review', 'direct'].includes(String(input.get(name(field, 'mode')))))
    if (!updates.length) return null
    const direct = updates.filter(field => input.get(name(field, 'mode')) === 'direct')
    const bulk = updates.filter(field => ['bulk', 'queue'].includes(String(input.get(name(field, 'batch')))))
    const queue = bulk.filter(field => input.get(name(field, 'batch')) === 'queue')
    grants.updateFields = { ...grants.updateFields, [key]: updates }
    if (direct.length) grants.directUpdate = { ...grants.directUpdate, [key]: direct }
    if (bulk.length) grants.bulkUpdate = { ...grants.bulkUpdate, [key]: bulk }
    if (queue.length) grants.queueUpdate = { ...grants.queueUpdate, [key]: queue }
  }
  return grants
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
