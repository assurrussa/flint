import type { Router } from '@inertiajs/core'

import { confirmAction } from './feedback.ts'
import { currentLocale, translate, type Language } from './locale.ts'
import {
  emptyConsent, fieldConsent, grantSummary, operationSummaries, type MCPExtraGrants, mcpRequests, selectConsent, type MCPConsent, type MCPResourceOption, type MCPSettings,
} from './mcpSettings.ts'
import { monitorTime } from './monitor.ts'

interface MCPClient {
  id: string
  name: string
  revision: string
  resources: MCPResourceOption[]
}

interface Grant extends MCPExtraGrants {
  id: string
  clientId: string
  name: string
  resources: string[]
  proposeCreate?: Record<string, string[]>
  proposeUpdate?: Record<string, string[]>
  createdAt: string
  expiresAt: string
  lastUsedAt?: string
  status: 'active' | 'suspended' | 'unavailable' | 'revoked' | 'expired' | 'invalid'
  revokeUrl?: string
}

export interface MCPClientsScreen extends MCPSettings {
  resourceUrl: string
  clients: MCPClient[]
  grants: Grant[]
}

interface ClientResponse {
  ok?: boolean
  grant?: Grant
  replacedId?: string
  nextUrl?: string
}

const statuses = {
  active: { label: 'Access granted', tone: 'success' },
  suspended: { label: 'Access suspended', tone: 'warning' },
  unavailable: { label: 'Could not verify access', tone: 'warning' },
  revoked: { label: 'Access revoked', tone: 'neutral' },
  expired: { label: 'Access expired', tone: 'neutral' },
  invalid: { label: 'Invalid grant', tone: 'neutral' },
}

export function grantView(grant: Grant, language: Language) {
  const badge = statuses[grant.status]
  const date = (label: string, time: string) => translate(language, label, { time: monitorTime(time, true, language) })
  return {
    status: translate(language, badge.label),
    tone: badge.tone,
    ...operationSummaries(grant),
    create: grant.status === 'active' ? grantSummary(grant.proposeCreate) : '',
    update: grant.status === 'active' ? grantSummary(grant.proposeUpdate) : '',
    issued: date('Granted {time}', grant.createdAt),
    expires: date('Expires {time}', grant.expiresAt),
    lastUsed: grant.lastUsedAt ? date('Last used {time}', grant.lastUsedAt) : translate(language, 'Never used'),
  }
}

const uncertain = 'Could not verify the result. Reload the client list before trying again.'

export function createMCPClients(screen: MCPClientsScreen, router: Pick<Router, 'on'>) {
  const listeners = new Set<() => void>()
  const empty = { client: undefined as MCPClient | undefined, ...emptyConsent(), error: '', notice: '' }
  let state = { ...empty, grants: screen.grants, nextUrl: screen.nextUrl, busy: false }
  const requests = mcpRequests<ClientResponse>(router, update, close, uncertain)
  function update(change: Partial<typeof state>) {
    state = { ...state, ...change }
    listeners.forEach(listener => listener())
  }
  function close() {
    requests.abort()
    update({ ...empty, busy: false })
  }
  function choose(clientId: string) {
    if (!screen.canIssue || screen.previousUrl || state.busy) return
    // Switching applications must clear consent even for overlapping resources.
    update({ ...empty, client: screen.clients.find(client => client.id === clientId) })
  }
  function revoked(id?: string) {
    return state.grants.map((grant): Grant => grant.id === id
      ? { ...grant, status: 'revoked', revokeUrl: undefined } : grant)
  }

  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    start: requests.start,
    open() { choose(screen.clients[0]?.id) },
    choose,
    close,
    select(kind: keyof MCPConsent, key: string, checked: boolean) {
      if (!state.client || state.busy) return
      update({ ...selectConsent(state.client.resources, state, kind, key, checked), error: '' })
    },
    submit(form: EventTarget | null, submitter: HTMLElement | null) {
      if (!(form instanceof HTMLFormElement) || state.busy || !state.client) return
      if (screen.sendCodeUrl && submitter?.getAttribute('name') === 'sendCode') {
        return requests.sendCode(form, screen.sendCodeUrl)
      }
      const { client, resources, proposeCreate, proposeUpdate } = state
      if (!resources.length) return update({ error: 'Select at least one resource.' })
      const input = new FormData(form)
      const operations = fieldConsent(input, client.resources, proposeUpdate, proposeCreate)
      if (!operations) return update({ error: 'Select at least one field for each operation.' })
      return requests.post(screen.issueUrl, {
        ...operations,
        ...(state.summary.length && { summary: state.summary }),
        ...(input.has('days') && { days: Number(input.get('days')) }),
        clientId: client.id, revision: client.revision, resources,
        ...(proposeCreate.length && { proposeCreate }), ...(proposeUpdate.length && { proposeUpdate }),
        current: input.get('current'), code: input.get('code') ?? '',
      }, data => {
        if (!data.grant || data.grant.clientId !== client.id) return update({ error: uncertain })
        form.reset()
        const grants = [data.grant, ...revoked(data.replacedId)]
        update({ ...empty, grants: grants.slice(0, screen.pageSize),
          nextUrl: grants.length > screen.pageSize ? data.nextUrl ?? state.nextUrl : state.nextUrl,
          notice: 'Access granted. Sign in from your MCP client.' })
      })
    },
    async revoke(grant: Grant) {
      if (!grant.revokeUrl || state.busy || state.client) return
      const { language } = currentLocale.getState()
      const source = state
      if (!await confirmAction({
        title: translate(language, 'Revoke access'),
        message: translate(language, 'Revoke access for “{name}” on all devices?', { name: grant.name }),
        confirmLabel: translate(language, 'Revoke'), cancelLabel: translate(language, 'Cancel'), danger: true,
      }) || state !== source) return
      return requests.post(grant.revokeUrl, {}, data => {
        if (!data.ok) return update({ error: uncertain })
        update({ grants: revoked(grant.id), notice: 'Access revoked on all devices.' })
      })
    },
  }
}
