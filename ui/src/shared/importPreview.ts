import type { Localized } from './contracts.ts'
import { readNotification } from './feedback.ts'
import { currentLocale, localized, localizedError, translate, type Language } from './locale.ts'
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
interface Preview extends Columns {
  ready: boolean
  total: number
  create: number
  update: number
  conflicts: number
  invalid: number
  rows: { number: number, status: keyof typeof statuses, values: Record<string, string> }[]
  errorCount: number
  errors: { number: number, field: string, message: string, code: string, params?: Record<string, number> }[]
}

interface State {
  busy: boolean
  error?: string
  columns?: Columns
  preview?: Preview
  issuesOnly: boolean
  hasFile: boolean
}

export interface ImportOptions {
  url: string
  formats: string[]
  maxBytes?: number
}

const initial: State = { busy: false, issuesOnly: false, hasFile: false }

function mapped(columns: Columns) {
  return columns.fields.every(({ key }) => Object.hasOwn(columns.mapping, key))
}

const isText = (value: unknown) => typeof value === 'string'
const isCount = (value: unknown) => typeof value === 'number' && Number.isSafeInteger(value) && value >= 0
const isRecord = (value: unknown) => !!value && typeof value === 'object' && !Array.isArray(value)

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
    Array.isArray(errors) && errors.every(error => isCount(error?.number) && isText(error.field) &&
      isText(error.message) && isText(error.code) && (error.params === undefined ||
        isRecord(error.params) && Object.values(error.params).every(isCount)))
}

// File contents and preview results live for the lifetime of one open dialog.
// Each request sends the original file. Remapping invalidates the last result.
export function createImportPreview({ url, formats, maxBytes }: ImportOptions) {
  let file: File | undefined
  let request: AbortController | undefined
  let state = initial
  const listeners = new Set<() => void>()

  function update(next: State) {
    state = next
    for (const listener of listeners) listener()
  }

  async function preview() {
    if (!file || state.busy || state.columns && !mapped(state.columns)) return
    const body = new FormData()
    body.set('file', file)
    body.set('format', file.name.split('.').pop()!.toLowerCase())
    if (state.columns) body.set('mapping', JSON.stringify(state.columns.mapping))
    request = new AbortController()
    const { signal } = request
    update({ ...state, busy: true, preview: undefined, error: undefined, issuesOnly: false })
    try {
      const { response, data } = await requestJSON<Preview & { message?: string, code?: string }>(url, 'POST', body, undefined, signal)
      if (signal.aborted) return
      if (!response.ok || !validPreview(data)) {
        const fallback = response.status === 413 ? 'The import exceeds the configured limits.'
          : !response.ok && rejectionNotice(response.status, response.headers)?.message
        const message = (isText(data.message) && data.message) || readNotification(data.notification)?.message ||
          fallback || 'Could not load the import preview.'
        const error = localizedError(currentLocale.getState().language, message, isText(data.code) ? data.code : undefined)
        update({ ...state, busy: false, error })
        return
      }
      const { headers, sample, fields, mapping } = data
      update({ ...state, busy: false, columns: { headers, sample, fields, mapping }, preview: data.ready ? data : undefined })
    } catch {
      if (!signal.aborted) update({ ...state, busy: false, error: 'Could not load the import preview.' })
    }
  }

  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    select(next?: File) {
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
      if (!columns || !columns.fields.some(field => field.key === key) ||
          !Number.isInteger(column) || column < 0 || column > columns.headers.length) return
      request?.abort()
      // Column numbers are one-based. Zero clears the selection.
      const mapping = Object.fromEntries(Object.entries(columns.mapping).filter(([field, index]) => field !== key && index !== column))
      if (column) mapping[key] = column
      update({ ...initial, hasFile: true, columns: { ...columns, mapping } })
    },
    preview,
    filter(issuesOnly: boolean) { update({ ...state, issuesOnly }) },
    dispose() {
      request?.abort()
      file = undefined
      state = initial
    },
  }
}

export function importView(state: State, { formats, maxBytes }: ImportOptions, language: Language) {
  const { columns, preview } = state
  const fields = columns?.fields.map(({ key, label, labels }) => {
    const column = Object.hasOwn(columns.mapping, key) ? columns.mapping[key] : 0
    return { key, label: localized(language, label, labels), column, sample: columns.sample?.[column - 1] }
  }) ?? []
  return {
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
    rows: preview?.rows.filter(row => !state.issuesOnly || row.status === 'conflict' || row.status === 'invalid')
      .map(row => ({ ...row, label: translate(language, statuses[row.status]), tone: tones[row.status] })),
    errors: preview?.errors.map(error => {
      // A generic error code can carry a more useful typed or host validation message.
      const text = translate(language, error.message)
      return {
        number: error.number, field: fields.find(field => field.key === error.field)?.label ?? '—',
        message: text === error.message ? localizedError(language, text, error.code, error.params) : text,
      }
    }),
    summary: preview && [
      ['Total', preview.total], ['Create', preview.create], ['Update', preview.update],
      ['Conflict', preview.conflicts], ['Invalid', preview.invalid],
    ] as const,
  }
}
