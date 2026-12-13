import type { Router } from '@inertiajs/core'

import { confirmAction, readNotification } from './feedback.ts'
import { currentLocale, translate, type Language } from './locale.ts'
import { monitorTime } from './monitor.ts'
import { rejectionNotice, requestJSON } from './request.ts'

interface PersonalKey {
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

interface KeyResource {
  key: string
  list?: string[]
  detail?: string[]
  filters?: string[]
  sorts?: string[]
  proposeCreate?: string[]
  proposeUpdate?: string[]
  createRequires?: string[]
}

export interface MCPKeysScreen {
  keys: PersonalKey[]
  resources: KeyResource[]
  proposalsUrl?: string
  canIssue: boolean
  codeLabel?: string
  sendCodeUrl?: string
  issueUrl: string
  pageSize: number
  previousUrl?: string
  nextUrl?: string
  back: string
  backLabel: string
}

function grantSummary(grant?: Record<string, string[]>) {
  return Object.entries(grant ?? {}).map(([resource, fields]) => `${resource} (${fields.join(', ')})`).join(' · ')
}

export function missingReads(item: KeyResource, resources: string[]) {
  return (item.createRequires ?? []).filter(key => !resources.includes(key))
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
  const empty = { resources: [] as string[], proposeCreate: [] as string[], proposeUpdate: [] as string[] }
  let state = { ...empty, keys: screen.keys, nextUrl: screen.nextUrl, creating: false, token: '', busy: false, error: '', notice: '' }
  let pending: AbortController | undefined
  function update(change: Partial<typeof state>) {
    state = { ...state, ...change }
    listeners.forEach(listener => listener())
  }
  function close() {
    pending?.abort()
    pending = undefined
    update({ ...empty, creating: false, token: '', busy: false, notice: '', error: '' })
  }

  async function post(url: string, body: object, success: (result: MCPResponse) => void) {
    if (pending) return
    pending = new AbortController()
    const { signal } = pending
    update({ busy: true, error: '', notice: '' })
    try {
      const { response, data } = await requestJSON<MCPResponse>(url, 'POST', body, {}, signal)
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
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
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
    open() { update({ ...empty, creating: true, error: '', notice: '' }) },
    select(kind: keyof typeof empty, key: string, checked: boolean) {
      if (pending || !state.creating) return
      const selected = checked ? [...state[kind], key] : state[kind].filter(value => value !== key)
      const next = { ...state, [kind]: selected }
      // Never restore proposal grants when a required read is unchecked and reselected.
      const resources = screen.resources.filter(item => next.resources.includes(item.key))
      update({
        resources: resources.map(item => item.key),
        proposeCreate: resources.filter(item => item.proposeCreate?.length && next.proposeCreate.includes(item.key) &&
          !missingReads(item, next.resources).length).map(item => item.key),
        proposeUpdate: resources.filter(item => item.proposeUpdate?.length && next.proposeUpdate.includes(item.key)).map(item => item.key),
      })
    },
    close,
    submit(form: EventTarget | null, submitter: HTMLElement | null) {
      if (!(form instanceof HTMLFormElement) || pending || !state.creating) return
      const input = new FormData(form)
      const current = input.get('current')
      if (screen.sendCodeUrl && submitter?.getAttribute('name') === 'sendCode') {
        const password = form.elements.namedItem('current')
        if (!(password instanceof HTMLInputElement) || !password.reportValidity()) return
        return post(screen.sendCodeUrl, { current }, data => {
          if (!data.ok) return update({ error: uncertain })
          update({ notice: 'Check your email for a verification code.' })
        })
      }
      const { resources, proposeCreate, proposeUpdate } = state
      if (!resources.length) return update({ error: 'Select at least one resource.' })
      return post(screen.issueUrl, {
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
      if (!key.revokeUrl || pending) return
      const { language } = currentLocale.getState()
      const source = state
      if (!await confirmAction({
        title: translate(language, 'Revoke key'),
        message: translate(language, 'Revoke “{name}” permanently? Clients will need a new key.', { name: key.name }),
        confirmLabel: translate(language, 'Revoke'), cancelLabel: translate(language, 'Cancel'), danger: true,
      }) || state !== source) return
      return post(key.revokeUrl, {}, data => {
        if (!data.ok) return update({ error: uncertain })
        update({ keys: state.keys.map(item => item.id === key.id ? { ...item, status: 'revoked', revokeUrl: undefined } : item),
          notice: 'Key revoked.' })
      })
    },
  }
}
