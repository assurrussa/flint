import type { Localized } from './contracts.ts'
import { confirmAction, readNotification } from './feedback.ts'
import { currentLocale, localized, localizedError, translate, type Language } from './locale.ts'
import { monitorTime } from './monitor.ts'
import { queueCommand, type Operation } from './operations.ts'
import { recordFileSize } from './recordDetail.ts'
import { rejectionNotice, requestJSON } from './request.ts'

interface Columns {
  headers: string[]
  sample: string[]
  fields: { key: string, label: string, labels?: Localized }[]
  mapping: Record<string, number>
}

const statuses = { create: 'Create', update: 'Update', conflict: 'Conflict', invalid: 'Invalid' }
const tones = { create: 'success', update: 'info', conflict: 'warning', invalid: 'danger' }
const outcomes = { created: 'Created', updated: 'Updated', unchanged: 'Unchanged',
  conflict: 'Conflict', invalid: 'Invalid', not_applied: 'Not applied' }
const outcomeTones = { created: 'success', updated: 'info', unchanged: 'neutral',
  conflict: 'warning', invalid: 'danger', not_applied: 'neutral' }
const pageSize = 25
interface Problem { number: number, field: string, message: string, code: string, params?: Record<string, number> }

interface Preview extends Columns {
  ready: boolean
  confirmation?: string
  canApply?: boolean
  confirmBefore?: string
  total: number
  create: number
  update: number
  conflicts: number
  invalid: number
  rows: { number: number, status: keyof typeof statuses, values: Record<string, string> }[]
  errorCount: number
  errors: Problem[]
}

interface Report {
  total: number
  created: number
  updated: number
  unchanged: number
  rows: { number: number, status: keyof typeof outcomes }[]
  errorCount?: number
  errors: Problem[]
}

interface State {
  busy: boolean
  queuing?: boolean
  applying?: boolean
  retry?: boolean
  report?: Report
  page: number
  error?: string
  columns?: Columns
  preview?: Preview
  issuesOnly: boolean
  hasFile: boolean
}

export interface ImportOptions {
  url: string
  applyUrl?: string
  queueUrl?: string
  operation?: Operation
  queued?: () => void
  formats: string[]
  maxBytes?: number
}

const initial: State = { busy: false, issuesOnly: false, hasFile: false, page: 1 }

function mapped(columns: Columns) {
  return columns.fields.every(({ key }) => Object.hasOwn(columns.mapping, key))
}

const isText = (value: unknown) => typeof value === 'string'
const isCount = (value: unknown) => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
const isRecord = (value: unknown) => !!value && typeof value === 'object' && !Array.isArray(value)

function validErrors(errors?: Problem[]): errors is Problem[] {
  return Array.isArray(errors) && errors.every(error => isCount(error?.number) && isText(error.field) &&
    isText(error.message) && isText(error.code) && (error.params === undefined ||
      isRecord(error.params) && Object.values(error.params).every(isCount)))
}

function validReport(report: Partial<Report> | undefined, preview: Preview | undefined, committed: boolean): report is Report {
  if (!report || !isCount(report.total) || preview && report.total !== preview.total || !Array.isArray(report.rows) ||
    report.rows.length !== report.total || !validErrors(report.errors)) return false
  if (report.errorCount !== undefined && (!isCount(report.errorCount) || report.errorCount < report.errors.length)) return false
  let previous = 1
  const counts = { created: 0, updated: 0, unchanged: 0 }
  for (const row of report.rows) {
    if (!isCount(row?.number) || row.number <= previous || !isText(row.status) || !Object.hasOwn(outcomes, row.status)) return false
    previous = row.number
    const { status } = row
    if (status === 'created' || status === 'updated' || status === 'unchanged') {
      if (!committed) return false
      counts[status]++
    } else if (committed) return false
  }
  return counts.created === report.created && counts.updated === report.updated && counts.unchanged === report.unchanged &&
    (!committed || (!preview || counts.created === preview.create && counts.updated + counts.unchanged === preview.update) &&
      !report.errors.length && !report.errorCount)
}

function expired(preview: Preview) {
  if (!preview.confirmBefore) return false
  const deadline = Date.parse(preview.confirmBefore)
  return !preview.canApply || !Number.isFinite(deadline) || deadline <= Date.now()
}

function canApply(preview?: Preview, background = false, retry = false) {
  if (!preview) return false
  // A lost acceptance can be recovered with the same command key. The server
  // enforces the original deadline if the first request never arrived.
  const valid = background
    ? preview.canApply === true && !preview.confirmation && (retry || !expired(preview))
    : !!preview.confirmation && isText(preview.confirmation)
  return valid && preview.total > 0 &&
    preview.total === preview.create + preview.update && !preview.invalid && !preview.conflicts &&
    !preview.errorCount && !preview.errors.length && preview.rows.every(row => row.status === 'create' || row.status === 'update')
}

// The response can contain a partial mapping or a complete preview. Validate
// renderable values here before publishing either state to React and Vue.
function validPreview(data: Partial<Preview>): data is Preview | (Columns & { ready: false }) {
  const { fields, headers, sample, mapping, ready, rows, errors } = data
  if (!Array.isArray(fields) || !fields.length || !fields.every(field =>
    isText(field?.key) && isText(field.label) && (field.labels === undefined ||
      isRecord(field.labels) && Object.values(field.labels).every(isText)))) return false
  if (!Array.isArray(headers) || !headers.length || !headers.every(isText) ||
    !Array.isArray(sample) || sample.length !== headers.length || !sample.every(isText) || !mapping || !isRecord(mapping)) return false
  const keys = new Set(fields.map(field => field.key))
  const selected = Object.entries(mapping)
  if (keys.size !== fields.length || new Set(Object.values(mapping)).size !== selected.length ||
    selected.some(([key, index]) => !keys.has(key) || !isCount(index) || index < 1 || index > headers.length) ||
    ready !== (selected.length === fields.length)) return false
  if (!ready) return true
  return [data.total, data.create, data.update, data.conflicts, data.invalid, data.errorCount].every(isCount) &&
    Array.isArray(rows) && rows.every(row => isCount(row?.number) && isText(row.status) && Object.hasOwn(statuses, row.status) &&
      isRecord(row.values) && fields.every(({ key }) => isText(row.values[key]))) &&
    validErrors(errors)
}

function importBody(file: File, columns?: Columns) {
  const body = new FormData()
  body.set('file', file)
  body.set('format', file.name.split('.').pop()!.toLowerCase())
  if (columns) body.set('mapping', JSON.stringify(columns.mapping))
  return body
}

function requestError(response: Response, data: { message?: string, code?: string, notification?: unknown }) {
  const fallback = response.status === 413 ? 'The import exceeds the configured limits.'
    : !response.ok && rejectionNotice(response.status, response.headers)?.message
  const message = (isText(data.message) && data.message) || readNotification(data.notification)?.message ||
    fallback || 'Could not load the import preview.'
  const { language } = currentLocale.getState()
  const translated = translate(language, message)
  return translated === message ? localizedError(language, message, isText(data.code) ? data.code : undefined) : translated
}

// Preview data lives only in the open dialog. Synchronous requests resend the
// file. A queued preview uses its own server-provided links after the first upload.
export function createImportPreview({ url, applyUrl, queueUrl, operation, queued, formats, maxBytes }: ImportOptions, confirm = confirmAction) {
  let file: File | undefined
  let background = false
  let enqueue = queueCommand()
  let deadline: ReturnType<typeof setTimeout> | undefined
  let request: AbortController | undefined
  let confirming = false
  let refresh = false
  let state = initial
  const listeners = new Set<() => void>()

  function update(next: State) {
    state = next
    for (const listener of listeners) listener()
  }

  async function queue(target: string, body: FormData | object, applying = false) {
    request = new AbortController()
    const { signal } = request
    update({ ...state, busy: true, queuing: true, applying, error: undefined })
    try {
      const error = await enqueue(target, body, signal)
      if (signal.aborted) return
      if (!error) {
        file = undefined
        update(initial)
        queued?.()
        return
      }
      update({ ...state, busy: false, applying: false, queuing: false, retry: applying && error.uncertain,
        preview: applying && !error.uncertain && error.code === 'import_stale' ? undefined : state.preview,
        error: error.uncertain ? 'The operation may be queued. Retry or check My operations.' : error.message })
    } catch {
      if (!signal.aborted) update({ ...state, busy: false, applying: false, queuing: false, retry: applying,
        error: 'The operation may be queued. Retry or check My operations.' })
    }
  }

  async function open() {
    if (!operation || state.busy) return
    request = new AbortController()
    const { signal } = request
    const isReport = operation.kind === 'import.apply'
    update({ ...initial, busy: true })
    try {
      if (isReport) {
        const { response, data } = await requestJSON<Report>(url, 'GET', undefined, undefined, signal)
        if (signal.aborted) return
        if (response.status === 410) {
          refresh = true
          update({ ...initial, error: 'The report is unavailable.' })
          return
        }
        const committed = operation.status === 'ready'
        if (!response.ok || !validReport(data, undefined, committed)) throw new Error('Invalid report')
        update({ ...initial, report: data, error: committed ? undefined : 'The import was not applied.' })
        return
      }
      const { response, data } = await requestJSON<Preview>(url, 'GET', undefined, undefined, signal)
      if (signal.aborted) return
      if (!response.ok || data.confirmation !== undefined || !validPreview(data)) throw new Error('Invalid preview')
      const { headers, sample, fields, mapping } = data
      update({ ...initial, columns: { headers, sample, fields, mapping }, preview: data.ready ? data : undefined })
      if (data.ready && data.confirmBefore) {
        clearTimeout(deadline)
        const expire = () => {
          if (state.preview === data && !state.busy && !state.retry) {
            update({ ...state, preview: { ...data, canApply: false },
              error: 'Preview the file again before applying it.' })
          }
        }
        const remaining = Date.parse(data.confirmBefore) - Date.now()
        if (data.canApply && remaining > 0) deadline = setTimeout(expire, remaining)
        else expire()
      }
    } catch {
      if (!signal.aborted) update({ ...initial, error: isReport ? 'Could not load the import report.' : 'Could not load the import preview.' })
    }
  }

  async function preview() {
    if (state.busy || state.retry || state.columns && !mapped(state.columns)) return
    if (operation) {
      if (operation.remapUrl && state.columns && (!state.preview || expired(state.preview))) return queue(operation.remapUrl, { mapping: state.columns.mapping })
      return
    }
    if (!file) return
    const body = importBody(file, state.columns)
    if (background && queueUrl) return queue(queueUrl, body)
    request = new AbortController()
    const { signal } = request
    update({ ...initial, busy: true, hasFile: true, columns: state.columns })
    try {
      const { response, data } = await requestJSON<Preview & { message?: string, code?: string }>(url, 'POST', body, undefined, signal)
      if (signal.aborted) return
      if (!response.ok || !validPreview(data)) {
        update({ ...state, busy: false, error: requestError(response, data) })
        return
      }
      const { headers, sample, fields, mapping } = data
      update({ ...state, busy: false, columns: { headers, sample, fields, mapping }, preview: data.ready ? data : undefined })
    } catch {
      if (!signal.aborted) update({ ...state, busy: false, error: 'Could not load the import preview.' })
    }
  }

  function uncertain() {
    // A committed response may have been lost. Keep the identical file, mapping
    // and confirmation until an explicit retry or the user closes the dialog.
    refresh = true
    update({ ...state, applying: false, busy: false, retry: true,
      error: 'The import result is unknown. Retry this request to check the result.' })
  }

  async function apply(trigger?: HTMLElement) {
    const checked = state.preview
    if (!applyUrl || confirming || state.busy || !checked || !canApply(checked, !!operation, state.retry)) return
    if (operation ? operation.kind !== 'import.preview' || operation.applyUrl !== applyUrl : !file) return
    if (!state.retry) {
      const { language } = currentLocale.getState()
      confirming = true
      try {
        if (!await confirm({
          title: translate(language, 'Apply import?'),
          message: translate(language, 'Entire file · Create {create} · Update {update}', { create: checked.create, update: checked.update }),
          confirmLabel: translate(language, 'Apply import'), cancelLabel: translate(language, 'Cancel'), trigger,
        }) || state.preview !== checked) return
      } finally {
        confirming = false
      }
    }
    if (operation) {
      if (!canApply(checked, true, state.retry)) {
        update({ ...state, error: 'Preview the file again before applying it.' })
        return
      }
      return queue(applyUrl, { confirmed: true }, true)
    }
    if (!file || !checked.confirmation) return
    const body = importBody(file, checked)
    body.set('confirmation', checked.confirmation)
    request = new AbortController()
    const { signal } = request
    update({ ...state, busy: true, applying: true, error: undefined, retry: false })
    try {
      const { response, data } = await requestJSON<Report & { report?: Report, code?: string, message?: string }>(
        applyUrl, 'POST', body, undefined, signal)
      if (signal.aborted) return
      if (!response.ok) {
        // A proxy failure or a throttled retry cannot rule out an earlier commit.
        if (response.status >= 500 || response.status === 408 || response.status === 429) return uncertain()
        const report = validReport(data.report, checked, false) ? data.report : undefined
        update({ ...initial, hasFile: true, columns: state.columns, error: requestError(response, data), report })
        return
      }
      if (!validReport(data, checked, true)) return uncertain()
      refresh = true
      file = undefined
      update({ ...initial, report: data })
    } catch {
      if (!signal.aborted) uncertain()
    }
  }

  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    open,
    select(next?: File, inBackground = false) {
      if (operation || state.applying || state.queuing || state.retry || state.report && !state.hasFile) return
      background = !!queueUrl && inBackground
      enqueue = queueCommand()
      request?.abort()
      file = undefined
      if (!next) return update(initial)
      if (!formats.some(format => next.name.toLowerCase().endsWith('.' + format))) {
        return update({ ...initial, error: 'Choose a supported file format.' })
      }
      if (maxBytes && next.size > maxBytes) return update({ ...initial, error: 'The import exceeds the configured limits.' })
      file = next
      update({ ...initial, hasFile: true })
      return preview()
    },
    assign(key: string, column: number) {
      const { columns } = state
      if (state.applying || state.queuing || state.retry || operation && !operation.remapUrl || !columns || !columns.fields.some(field => field.key === key) ||
          !Number.isInteger(column) || column < 0 || column > columns.headers.length) return
      request?.abort()
      // Column numbers are one-based. Zero clears the selection.
      const mapping = Object.fromEntries(Object.entries(columns.mapping).filter(([field, index]) => field !== key && index !== column))
      if (column) mapping[key] = column
      enqueue = queueCommand()
      update({ ...initial, hasFile: !operation, columns: { ...columns, mapping } })
    },
    preview,
    apply,
    close(dismiss: (refresh: boolean) => void) {
      if (!state.applying) dismiss(refresh)
    },
    page(page: number) {
      if (state.report && Number.isInteger(page) && page >= 1 && page <= Math.ceil(state.report.total / pageSize)) {
        update({ ...state, page })
      }
    },
    filter(issuesOnly: boolean) { update({ ...state, issuesOnly }) },
    dispose() {
      clearTimeout(deadline)
      request?.abort()
      file = undefined
      state = initial
    },
  }
}

export function importView(state: State, { formats, maxBytes, applyUrl, operation }: ImportOptions, language: Language) {
  const { columns, preview, report, page } = state
  const step = report || operation?.reportUrl ? 'Results' : preview ? 'Review' : columns || operation ? 'Mapping' : 'File'
  const stages = ['File', 'Mapping', 'Review']
  if (applyUrl || step === 'Results') stages.push('Results')
  const confirmBefore = operation && !state.retry && preview?.canApply && !expired(preview) && preview.confirmBefore
  const fields = columns?.fields.map(({ key, label, labels }) => {
    const column = Object.hasOwn(columns.mapping, key) ? columns.mapping[key] : 0
    return { key, label: localized(language, label, labels), column, sample: columns.sample?.[column - 1] }
  }) ?? []
  return {
    stages: stages.map(label => ({ label, current: label === step })),
    needsCorrection: !!preview && !!(preview.conflicts || preview.invalid || preview.errorCount),
    locked: !!state.applying || !!state.queuing || !!state.retry || !!operation && !operation.remapUrl,
    canApply: !!applyUrl && canApply(preview, !!operation, state.retry),
    confirmBefore: confirmBefore && translate(language, 'Confirm before {time}', {
      time: monitorTime(confirmBefore, true, language),
    }),
    canPreview: operation ? !!operation.remapUrl && !!columns : state.hasFile,
    showPreview: operation
      ? !state.retry && !!operation.remapUrl && !!columns && (!preview || expired(preview))
      : !report || !!state.hasFile,
    committed: !!report && !state.error,
    rowTitle: report ? 'Import results' : 'Preview rows',
    pageCount: report ? Math.ceil(report.total / pageSize) : 0,
    accept: formats.map(format => '.' + format).join(','),
    formats: formats.join(', ').toUpperCase(),
    limit: maxBytes && (maxBytes % (1 << 20) === 0
      ? translate(language, '{size} MiB', { size: maxBytes / (1 << 20) })
      : recordFileSize(maxBytes, language)),
    fields,
    columnError: columns && columns.headers.length < fields.length
      ? translate(language, 'Too few columns. Choose a file with at least {count} columns.', { count: fields.length })
      : undefined,
    complete: !columns || mapped(columns),
    rows: report
      ? report.rows.slice((page - 1) * pageSize, page * pageSize)
        .map(row => ({ ...row, label: translate(language, outcomes[row.status]), tone: outcomeTones[row.status], values: undefined }))
      : preview?.rows.filter(row => !state.issuesOnly || row.status === 'conflict' || row.status === 'invalid')
        .map(row => ({ ...row, label: translate(language, statuses[row.status]), tone: tones[row.status] })),
    errorCount: preview?.errorCount ?? report?.errorCount ?? report?.errors.length ?? 0,
    errors: (preview ?? report)?.errors.map(error => {
      // A generic error code can carry a more useful typed or host validation message.
      const text = translate(language, error.message)
      return {
        number: error.number, field: fields.find(field => field.key === error.field)?.label ?? '—',
        message: text === error.message ? localizedError(language, text, error.code, error.params) : text,
      }
    }),
    summary: report ? [
      ['Total', report.total], ['Created', report.created], ['Updated', report.updated], ['Unchanged', report.unchanged],
    ] as const : preview && [
      ['Total', preview.total], ['Create', preview.create], ['Update', preview.update],
      ['Conflict', preview.conflicts], ['Invalid', preview.invalid],
    ] as const,
  }
}
