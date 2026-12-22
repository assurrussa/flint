import type { FieldValue } from './contracts.ts'
import { display } from './list.ts'
import { translate, type Language } from './locale.ts'
import { monitorTime } from './monitor.ts'
import { rejectionNotice, requestJSON } from './request.ts'

const statuses = {
  queued: { label: 'Queued', tone: 'info' },
  running: { label: 'Running', tone: 'info' },
  stopped: { label: 'Stopped', tone: 'neutral' },
  failed: { label: 'Failed', tone: 'warning' },
  pending: { label: 'Pending', tone: 'warning' },
  applied: { label: 'Applied', tone: 'success' },
  rejected: { label: 'Rejected', tone: 'neutral' },
  stale: { label: 'Out of date', tone: 'warning' },
  expired: { label: 'Proposal expired', tone: 'neutral' },
}

interface Proposal {
  proposalId: string
  operation: 'create' | 'update'
  resource: string
  id?: string
  keyName: string
  sourceKind?: 'key' | 'remote'
  sourceName?: string
  clientId?: string
  createdAt: string
  expiresAt: string
  status: keyof typeof statuses
  reviewPath: string
}

export interface MCPProposalsScreen {
  items: Proposal[]
  reviewUrl?: string
  previousUrl?: string
  nextUrl?: string
  back: string
  backLabel?: string
}

interface Change {
  field: string
  label: string
  before?: FieldValue
  after: FieldValue
  displayAfter?: string
  currency?: string
  fractionDigits?: number
}

interface Review extends Proposal {
  title: string
  changes: Change[]
}

interface Decision {
  proof?: string
  applyUrl?: string
  rejectUrl?: string
}

export function proposalView(item: Proposal, language: Language) {
  const status = statuses[item.status]
  const name = item.sourceName ?? item.keyName
  return {
    operation: translate(language, item.operation === 'create' ? 'Create record' : 'Update record'),
    source: item.sourceKind === 'remote'
      ? translate(language, 'MCP client · {name}', { name: item.clientId ? `${name} (${item.clientId})` : name })
      : translate(language, 'MCP key · {name}', { name }),
    record: item.id ? `${item.resource} #${item.id}` : item.resource,
    created: monitorTime(item.createdAt, true, language),
    expires: translate(language, 'Expires {time}', { time: monitorTime(item.expiresAt, true, language) }),
    status: translate(language, status.label),
    tone: status.tone,
  }
}

const invisible = /^ +| +$| {2,}|[^\S ]|[\p{Cc}\p{Cf}\p{Default_Ignorable_Code_Point}\u2800]/gu

function needsQuotes(value?: FieldValue) {
  return typeof value === 'string' && (value === '' || value === '—' || /["\\]/.test(value) || value.search(invisible) >= 0)
}

// Quote both sides of an ambiguous change. Keep JSON escapes reversible,
// including separate UTF-16 escapes for characters outside the BMP.
function quotedText(value: string) {
  const text = JSON.stringify(value).slice(1, -1).replace(invisible, match =>
    match.split('').map(unit => '\\u' + unit.charCodeAt(0).toString(16).padStart(4, '0')).join(''))
  return '"' + text + '"'
}

export function changeView(change: Change, language: Language) {
  const quote = needsQuotes(change.before) || needsQuotes(change.after)
  const format = (value?: FieldValue) => quote && typeof value === 'string'
    ? quotedText(value) : display(value, language, change.currency, change.fractionDigits)
  const after = format(change.after)
  const title = change.displayAfter && needsQuotes(change.displayAfter) ? quotedText(change.displayAfter) : change.displayAfter
  return {
    field: change.field, label: change.label || change.field, before: format(change.before),
    after: title ? `${title} (#${after})` : after,
  }
}

interface ReviewState {
  review?: Review
  busy: boolean
  error: string
  remaining?: string
  canApply?: boolean
  canReject?: boolean
}

const unavailable = 'Could not load the proposal. Refresh to check its status.'
const uncertain = 'No decision was confirmed. Review the proposal again.'

// The Inertia page contains only a link. Load a fresh decision proof on each
// visit and keep it in this controller, outside the render state and history.
export function createMCPReview(url?: string) {
  let state: ReviewState = { busy: !!url, error: '' }
  const listeners = new Set<() => void>()
  let decision: Decision | undefined
  let pending: AbortController | undefined
  let timer: ReturnType<typeof setTimeout> | undefined
  let deadline = 0
  function update(next: ReviewState) {
    state = next
    listeners.forEach(listener => listener())
  }
  function clear() {
    clearTimeout(timer)
    decision = undefined
    pending?.abort()
    pending = undefined
    update({ busy: false, error: '' })
  }
  function tick(now = Date.now()) {
    const review = state.review
    if (review?.status !== 'pending') return
    const left = deadline - now
    const seconds = Math.ceil(left / 1000)
    if (seconds > 0) {
      update({ ...state, remaining: `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}` })
      timer = setTimeout(tick, Math.min(left, 1000))
    } else {
      // Resolve expiry against the server, including a decision in another tab.
      void refresh()
    }
  }
  async function load(signal: AbortSignal, notice = '', rechecked = false): Promise<void> {
    if (!url || signal.aborted) return
    try {
      const started = Date.now()
      const { response, data } = await requestJSON<Review & Decision>(url, 'GET', undefined, {}, signal)
      if (signal.aborted) return
      if (!response.ok || response.redirected) {
        update({ busy: false, error: rejectionNotice(response.status, response.headers)?.message ?? unavailable })
        return
      }
      const { proof, applyUrl, rejectUrl, ...review } = data
      if (!review.proposalId || !review.status || !Object.hasOwn(statuses, review.status) || !Array.isArray(review.changes)) {
        update({ busy: false, error: unavailable })
        return
      }
      const now = Date.now()
      if (review.status === 'pending') {
        const expires = Date.parse(review.expiresAt ?? '')
        const server = Date.parse(response.headers.get('Date') ?? '')
        // Use the same local deadline for the timer and both actions. Count
        // the request time against the server's remaining window.
        deadline = Number.isFinite(server) ? started + (expires - server) : expires
        if (!(deadline > now) || (!rechecked && expires <= now)) {
          // Recheck once if either clock suggests expiry during delivery.
          if (!rechecked) {
            update({ busy: true, error: '' })
            await load(signal, notice, true)
            return
          }
          update({ busy: false, error: unavailable })
          return
        }
        if (proof) decision = { proof, applyUrl, rejectUrl }
      }
      update({
        busy: false, review: review as Review, error: review.status === 'pending' ? notice : '',
        canApply: !!decision?.applyUrl, canReject: !!decision?.rejectUrl,
      })
      tick(now)
    } catch {
      if (!signal.aborted) update({ busy: false, error: unavailable })
    } finally {
      if (!signal.aborted) pending = undefined
    }
  }
  function refresh() {
    if (!url || pending) return
    clearTimeout(timer)
    decision = undefined
    pending = new AbortController()
    update({ busy: true, error: '' })
    return load(pending.signal)
  }
  async function decide(action: 'apply' | 'reject') {
    const endpoint = action === 'apply' ? decision?.applyUrl : decision?.rejectUrl
    if (pending || !decision?.proof || !endpoint) return
    if (Date.now() >= deadline) return refresh()
    const { proof } = decision
    decision = undefined
    clearTimeout(timer)
    pending = new AbortController()
    const { signal } = pending
    update({ ...state, busy: true, error: '' })
    let notice = uncertain
    try {
      const { response } = await requestJSON(endpoint, 'POST', { proof }, {}, signal)
      if (!response.ok && response.status < 500) notice = rejectionNotice(response.status, response.headers)?.message ?? uncertain
    } catch {
      // A lost response may follow a committed change. Only read the result.
    }
    await load(signal, notice)
  }
  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    start() {
      if (!url) return
      const restore = (event: PageTransitionEvent) => { if (event.persisted) void refresh() }
      window.addEventListener('pagehide', clear)
      window.addEventListener('pageshow', restore)
      void refresh()
      return () => {
        window.removeEventListener('pagehide', clear)
        window.removeEventListener('pageshow', restore)
        clear()
      }
    },
    refresh, decide,
  }
}
