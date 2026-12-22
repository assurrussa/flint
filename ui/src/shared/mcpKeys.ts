import type { Router } from '@inertiajs/core'

import { confirmAction } from './feedback.ts'
import { currentLocale, translate, type Language } from './locale.ts'
import { monitorTime } from './monitor.ts'
import { emptyConsent, fieldConsent, grantSummary, operationSummaries, type MCPExtraGrants, mcpRequests, selectConsent, type MCPResourceOption, type MCPSettings } from './mcpSettings.ts'

interface PersonalKey extends MCPExtraGrants {
  id: string
  name: string
  resources: string[]
  proposeCreate?: Record<string, string[]>
  proposeUpdate?: Record<string, string[]>
  createdAt: string
  expiresAt: string
  status: 'active' | 'suspended' | 'unavailable' | 'revoked' | 'expired' | 'invalid'
  revokeUrl?: string
}

export interface MCPKeysScreen extends MCPSettings {
  keys: PersonalKey[]
  resources: MCPResourceOption[]
}

const status = {
  active: { label: 'Active key', tone: 'success' },
  suspended: { label: 'Access suspended', tone: 'warning' },
  unavailable: { label: 'Could not verify access', tone: 'warning' },
  revoked: { label: 'Key revoked', tone: 'neutral' },
  expired: { label: 'Key expired', tone: 'neutral' },
  invalid: { label: 'Key invalid', tone: 'neutral' },
}

export function mcpKeyView(key: PersonalKey, language: Language) {
  const badge = status[key.status]
  return {
    status: translate(language, badge.label),
    tone: badge.tone,
    ...operationSummaries(key),
    create: grantSummary(key.proposeCreate),
    update: grantSummary(key.proposeUpdate),
    issued: translate(language, 'Issued {time}', { time: monitorTime(key.createdAt, true, language) }),
    expires: translate(language, 'Expires {time}', { time: monitorTime(key.expiresAt, true, language) }),
  }
}

interface MCPResponse {
  ok?: boolean
  token?: string
  key?: PersonalKey
  nextUrl?: string
}

const uncertain = 'Could not verify the result. Reload the key list before trying again.'

// Keep credentials in uncontrolled form fields and the one-time result in this
// mounted page only. Never mutate the props that Inertia stores in history.
export function createMCPKeys(screen: MCPKeysScreen, router: Pick<Router, 'on'>) {
  const listeners = new Set<() => void>()
  const empty = emptyConsent()
  let state = { ...empty, keys: screen.keys, nextUrl: screen.nextUrl, creating: false, token: '', busy: false, error: '', notice: '' }
  const requests = mcpRequests<MCPResponse>(router, update, close, uncertain)
  function update(change: Partial<typeof state>) {
    state = { ...state, ...change }
    listeners.forEach(listener => listener())
  }
  function close() {
    requests.abort()
    update({ ...empty, creating: false, token: '', busy: false, notice: '', error: '' })
  }

  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    start: requests.start,
    open() { update({ ...empty, creating: true, error: '', notice: '' }) },
    select(kind: keyof typeof empty, key: string, checked: boolean) {
      if (state.busy || !state.creating) return
      update(selectConsent(screen.resources, state, kind, key, checked))
    },
    close,
    submit(form: EventTarget | null, submitter: HTMLElement | null) {
      if (!(form instanceof HTMLFormElement) || state.busy || !state.creating) return
      const input = new FormData(form)
      const current = input.get('current')
      if (screen.sendCodeUrl && submitter?.getAttribute('name') === 'sendCode') {
        return requests.sendCode(form, screen.sendCodeUrl)
      }
      const { resources, proposeCreate, proposeUpdate } = state
      if (!resources.length) return update({ error: 'Select at least one resource.' })
      const operations = fieldConsent(input, screen.resources, proposeUpdate, proposeCreate)
      if (!operations) return update({ error: 'Select at least one field for each operation.' })
      return requests.post(screen.issueUrl, {
        ...operations,
        ...(state.summary.length && { summary: state.summary }),
        ...(input.has('days') && { days: Number(input.get('days')) }),
        name: String(input.get('name')).trim(), resources, current, code: input.get('code') ?? '',
        ...(proposeCreate.length && { proposeCreate }), ...(proposeUpdate.length && { proposeUpdate }),
      }, data => {
        if (!data.token || !data.key) return update({ error: uncertain })
        form.reset()
        const keys = [data.key, ...state.keys]
        const overflow = keys.length > screen.pageSize
        update({
          creating: false, token: data.token, keys: keys.slice(0, screen.pageSize),
          nextUrl: overflow ? data.nextUrl ?? state.nextUrl : state.nextUrl,
        })
      })
    },
    async copy() {
      if (!state.token) return
      const source = state
      try {
        await navigator.clipboard.writeText(state.token)
        if (state === source) update({ notice: 'Key copied.', error: '' })
      } catch {
        if (state === source) update({ error: 'Select and copy the key manually.' })
      }
    },
    async revoke(key: PersonalKey) {
      if (!key.revokeUrl || state.busy) return
      const { language } = currentLocale.getState()
      const source = state
      if (!await confirmAction({
        title: translate(language, 'Revoke key'),
        message: translate(language, 'Revoke “{name}” permanently? Clients will need a new key.', { name: key.name }),
        confirmLabel: translate(language, 'Revoke'), cancelLabel: translate(language, 'Cancel'), danger: true,
      }) || state !== source) return
      return requests.post(key.revokeUrl, {}, data => {
        if (!data.ok) return update({ error: uncertain })
        update({ keys: state.keys.map(item => item.id === key.id ? { ...item, status: 'revoked', revokeUrl: undefined } : item),
          notice: 'Key revoked.' })
      })
    },
  }
}
