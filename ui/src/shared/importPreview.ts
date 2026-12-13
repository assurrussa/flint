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
      if (!response.ok || !data.fields?.length || !data.headers?.length || !data.sample || !data.mapping ||
          typeof data.ready !== 'boolean' || data.ready && (!Array.isArray(data.rows) || !Array.isArray(data.errors))) {
        const message = data.message || readNotification(data.notification)?.message ||
          rejectionNotice(response.status, response.headers)?.message || 'Could not load the import preview.'
        update({ ...state, busy: false, error: localizedError(currentLocale.getState().language, message, data.code) })
        return
      }
      const { headers, sample, fields, mapping } = data
      update({ ...state, busy: false, columns: { headers, sample, fields, mapping }, preview: data.ready ? data as Preview : undefined })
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
