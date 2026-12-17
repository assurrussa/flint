import { currentLocale, recordCount, translate, type Language } from './locale.ts'
import { monitorTime } from './monitor.ts'
import { requestJSON } from './request.ts'
import type { ListRecord } from './contracts.ts'

export interface Change {
  key: string
  label: string
  currency?: string
  before: string
  after: string
}

interface EventSummary {
  id: string
  kind: string
  action?: string
  exportFormat?: string
  exportRows?: number
  exportSkipped?: number
  restoredFrom?: string
  actor: string
  source: string
  outcome?: string
  createdAt: string
}

interface RecordEvent extends EventSummary {
  revision?: string
  changes?: Change[]
  version: boolean
}

interface HistoryPage {
  entries: RecordEvent[]
  next?: string
  revision: string
  restoreUrl?: string
  compareUrl?: string
}

interface Preview {
  version: string
  revision: string
  changes: Change[]
  fields: string[]
}

interface State {
  page?: HistoryPage
  busy: boolean
  writing: boolean
  error?: string
  notice?: string
  from: string
  to: string
  comparison?: Change[]
  preview?: Preview
}

// A colon is not valid in a host field, tab or relationship key.
export const historyTab = ':history'

// Track actual openings, not list reloads, tab changes or repeated mount effects.
export function createViewReporter() {
  let open: string | undefined
  return (row: Pick<ListRecord, 'id' | 'historyViewUrl'> | null) => {
    if (open === row?.id) return
    open = row?.id
    if (!row?.historyViewUrl) return
    const signal = new AbortController().signal
    void requestJSON(row.historyViewUrl, 'POST', {}, undefined, signal).catch(() => {})
  }
}

const eventNames = new Map([
  ['record.created', 'Record created'],
  ['record.updated', 'Record updated'],
  ['record.trashed', 'Moved to trash'],
  ['record.deleted', 'Record deleted'],
  ['record.restored', 'Record restored'],
  ['record.viewed', 'Record viewed'],
  ['relation.attached', 'Record attached'],
  ['relation.detached', 'Record detached'],
])

export function eventTitle(event: EventSummary, language: Language) {
  if (event.kind === 'resource.export') {
    const count = event.exportRows === undefined ? '' : recordCount(language, event.exportRows)
    const skipped = event.exportSkipped ? translate(language, 'Skipped {count}', { count: event.exportSkipped }) : ''
    return [translate(language, 'Export'), event.exportFormat?.toUpperCase(), count, skipped].filter(Boolean).join(' · ')
  }
  if (event.kind === 'record.version_restored') {
    return event.restoredFrom
      ? translate(language, 'Version restored from #{number}', { number: event.restoredFrom })
      : translate(language, 'Version restored')
  }
  const label = eventNames.get(event.kind)
  return [label ? translate(language, label) : event.kind, event.action].filter(Boolean).join(' · ')
}

const sources = new Map([
  ['panel', 'Admin panel'], ['api', 'API'], ['queue', 'Queue'], ['cli', 'Command line'],
  ['workflow', 'Workflow'], ['mcp', 'MCP'],
])
const outcomes = new Map([['success', 'Success'], ['denied', 'Denied'], ['error', 'Error']])

function labelFor(names: Map<string, string>, key: string, language: Language) {
  const label = names.get(key)
  return label ? translate(language, label) : key
}

export function eventActor(event: EventSummary, language: Language) {
  return [event.actor, labelFor(sources, event.source, language), labelFor(outcomes, event.outcome ?? '', language)]
    .filter(Boolean).join(' · ')
}

export function versionLabel(event: RecordEvent, language: Language) {
  return translate(language, 'Version {number}', { number: event.revision || '#' + event.id })
}

export function eventTime(event: EventSummary, language: Language) {
  return monitorTime(event.createdAt, true, language)
}

async function read<T>(url: string, params: Record<string, string>, signal: AbortSignal): Promise<T> {
  const query = new URLSearchParams(params).toString()
  const response = await fetch(url + (query ? (url.includes('?') ? '&' : '?') + query : ''), {
    headers: { Accept: 'application/json', 'X-Flint-Locale': currentLocale.getState().language },
    cache: 'no-store', redirect: 'error', signal,
  })
  if (!response.ok) throw new Error('History unavailable')
  return response.json()
}

function changes(value: unknown): Change[] {
  if (!Array.isArray(value) || value.some(item => !item || typeof item.key !== 'string' ||
      typeof item.label !== 'string' || typeof item.before !== 'string' || typeof item.after !== 'string')) {
    throw new Error('Invalid history changes')
  }
  return value
}

async function readPage(url: string, cursor: string, signal: AbortSignal) {
  const page = await read<HistoryPage>(url, cursor ? { cursor } : {}, signal)
  if (!Array.isArray(page.entries)) throw new Error('Missing history')
  for (const entry of page.entries) {
    if (typeof entry.id !== 'string' || typeof entry.createdAt !== 'string' || typeof entry.kind !== 'string' ||
        typeof entry.actor !== 'string' || typeof entry.source !== 'string') throw new Error('Invalid history event')
    if (entry.changes !== undefined) changes(entry.changes)
  }
  return page
}

// Only mount a reader for the selected record and tab. A preview owns the
// expected revision; a later list refresh must never advance it silently.
export function createHistory(url: string, refresh: () => void) {
  let state: State = { busy: false, writing: false, from: '', to: '' }
  let pending: AbortController | undefined
  const listeners = new Set<() => void>()
  function show(patch: Partial<State>) {
    state = { ...state, ...patch }
    listeners.forEach(listener => listener())
  }

  async function request(run: (signal: AbortSignal) => Promise<Partial<State>>, patch: Partial<State>) {
    if (state.writing) return
    pending?.abort()
    const controller = pending = new AbortController()
    show({ busy: true, error: undefined, notice: undefined, ...patch })
    try {
      const result = await run(controller.signal)
      if (!controller.signal.aborted) show({ ...result, busy: false })
    } catch {
      // A denial may have invalidated the entire page, including old previews.
      if (!controller.signal.aborted) show({
        page: undefined, busy: false, error: 'Could not load record history.', preview: undefined, comparison: undefined,
      })
    }
  }

  function load(cursor = '', notice?: string) {
    const previous = cursor ? state.page : undefined
    return request(async signal => {
      let page = await readPage(url, cursor, signal)
      // Cursor pages describe an older slice. If anything changed, re-read
      // the head instead of presenting a stale slice as the current record.
      const append = previous && previous.revision === page.revision && previous.restoreUrl === page.restoreUrl
      if (append) page.entries = [...previous.entries, ...page.entries]
      else if (previous && !signal.aborted) page = await readPage(url, '', signal)
      const versions = page.entries.filter(entry => entry.version)
      return {
        page,
        preview: append && state.preview?.revision === page.revision ? state.preview : undefined,
        from: append && state.from || versions[1]?.id || '',
        to: append && state.to || versions[0]?.id || '',
      }
    }, { page: previous, notice, comparison: undefined, preview: previous && state.preview })
  }

  function compare() {
    const { page, from, to } = state
    if (!page?.compareUrl || !from || !to || from === to) return
    return request(async signal => {
      const data = await read<{ changes: Change[] }>(page.compareUrl!, { from, to }, signal)
      return { comparison: changes(data.changes) }
    }, { comparison: undefined, preview: undefined })
  }

  function preview(version: string) {
    const target = state.page?.restoreUrl
    if (!target) return
    return request(async signal => {
      const data = await read<{ changes: Change[], revision: string }>(target, { version }, signal)
      if (typeof data.revision !== 'string' || !data.revision) throw new Error('Missing revision')
      return { preview: { version, revision: data.revision, changes: changes(data.changes), fields: [] } }
    }, { comparison: undefined, preview: undefined })
  }

  async function restore() {
    const { page, preview } = state
    if (!page?.restoreUrl || !preview?.fields.length || state.busy) return
    const { version, revision, fields } = preview
    show({ busy: true, writing: true, error: undefined, notice: undefined })
    let notice = 'Could not confirm restoration. Review the current version.'
    try {
      const { response, data } = await requestJSON<{ ok: boolean }>(page.restoreUrl, 'POST', { version, revision, fields })
      if (response.status === 409) notice = 'The record changed. Review the new version before restoring.'
      else if (response.ok && data.ok) notice = 'Selected fields restored.'
      else if (!response.ok && response.status < 500) notice = 'The selected fields could not be restored.'
    } catch {
      // The server may have committed. Re-read the record, never retry the mutation.
    }
    show({ writing: false, preview: undefined })
    refresh()
    if (listeners.size) await load('', notice)
  }

  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
        if (!listeners.size) pending?.abort()
      }
    },
    load, compare, preview, restore,
    select(key: 'from' | 'to', value: string) {
      if (!state.busy) show({ [key]: value, comparison: undefined, preview: undefined })
    },
    toggle(key: string) {
      const { preview } = state
      if (state.busy || !preview?.changes.some(change => change.key === key)) return
      const fields = new Set(preview.fields)
      if (!fields.delete(key)) fields.add(key)
      show({ preview: { ...preview, fields: Array.from(fields) } })
    },
    cancel() {
      if (!state.busy) show({ comparison: undefined, preview: undefined })
    },
  }
}

interface AuditEntry extends EventSummary {
  resource: string
  recordId: string
  outcome: string
}

export interface AuditLog {
  database?: string
  databases?: { key: string; label: string }[]
  url: string
  filters?: Record<string, string>
  entries: AuditEntry[]
  next?: string
}

export const auditFilters = [
  ['from', 'From date (UTC)'], ['until', 'Through date (UTC)'], ['actor', 'Actor'], ['resource', 'Resource'],
  ['recordId', 'Record ID'], ['action', 'Action'], ['source', 'Source'], ['outcome', 'Outcome'], ['groupId', 'Group ID'],
] as const

export function secondaryAuditFilter(key: string) {
  return !['from', 'until', 'actor', 'resource'].includes(key)
}

export function auditPeriod(values: Record<string, string>, language: Language) {
  // The endpoint accepts inclusive UTC days. Reflect both boundaries in the operator's zone.
  const local = (day: string, end: boolean) => {
    if (!day) return '…'
    const date = new Date(day + (end ? 'T23:59:59Z' : 'T00:00:00Z'))
    return Number.isNaN(date.getTime()) ? '…' : monitorTime(date.toISOString(), true, language)
  }
  return values.from || values.until ? local(values.from, false) + ' – ' + local(values.until, true) : ''
}

export function auditSuggestions(key: string, language: Language) {
  const options = key === 'source' ? sources : key === 'outcome' ? outcomes : undefined
  return options && Array.from(options, ([value, label]) => ({ value, label: translate(language, label) }))
}

export function auditInvalidField(query: Record<string, string>) {
  if (query.actor && !/^[^/]+\/.+/.test(query.actor)) return 'actor'
  if (query.from && query.until && query.from > query.until) return 'until'
  return ''
}

export function auditFilterError(query: Record<string, string>) {
  const key = auditInvalidField(query)
  if (key === 'actor') return 'Enter an actor as namespace/ID.'
  if (key === 'until') return 'The end date must be on or after the start date.'
  return ''
}

export function auditQuery(form: HTMLFormElement) {
  const data = new FormData(form)
  const query: Record<string, string> = {}
  const database = data.get('database')
  if (typeof database === 'string' && database) query.database = database
  for (const [key] of auditFilters) {
    const value = String(data.get(key) ?? '').trim()
    if (value) query[key] = value
  }
  return query
}

export function auditGrid(audit: AuditLog, language: Language) {
  const columns = [
    ['time', 'Date and time'], ['actor', 'Actor'], ['source', 'Source'], ['record', 'Record'],
    ['event', 'Event'], ['outcome', 'Outcome'],
  ].map(([key, label]) => ({
    key, label: translate(language, label),
    minWidth: key === 'time' ? 176 : key === 'actor' || key === 'record' ? 144 : 112,
  }))
  const rows = (audit.entries ?? []).map(entry => ({
    id: entry.id,
    values: {
      time: eventTime(entry, language), actor: entry.actor, source: labelFor(sources, entry.source, language),
      record: [entry.resource, entry.recordId].filter(Boolean).join(' · '),
      event: eventTitle(entry, language), outcome: labelFor(outcomes, entry.outcome, language),
    },
  }))
  return { columns, rows, label: translate(language, 'Audit log'), emptyLabel: translate(language, 'No events found.') }
}
