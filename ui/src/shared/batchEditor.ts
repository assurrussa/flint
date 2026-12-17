import type {
  BatchEditApplyResult,
  BatchEditColumn,
  BatchEditConflict,
  BatchEditDescriptor,
  BatchEditPreview,
  BatchEditRow,
  FieldValue,
} from './contracts.ts'
import { localized, type Language } from './locale.ts'
import { display } from './list.ts'
import { panelRequest, type PanelRequestOptions } from './panelRequest.ts'
import {
  createWriteState,
  type WriteEngine,
  type WritePayload,
  type WriteReply,
  type WriteState,
} from './writeState.ts'

export type BatchEditRefreshReason = 'applied' | 'denied' | 'unknown' | 'manual'

export interface BatchEditRowMeta {
  /** Display-only group. Never used for authorization. */
  group?: string
  id: string
  label?: string
  values?: Record<string, unknown>
}

export interface BatchEditRecordInput {
  id: string
  revision: string
  values: Record<string, FieldValue>
}

export interface BatchEditorRequestFn {
  <T = unknown>(url: string, options?: PanelRequestOptions): Promise<{
    response: { status: number; headers?: Headers; ok: boolean }
    data?: T
  }>
}

export interface BatchEditorOptions {
  collectionUrl?: string
  request?: BatchEditorRequestFn
  notifyOnOutcome?: boolean
  onRefresh?: (reason: BatchEditRefreshReason) => void | Promise<BatchEditDescriptor | null | undefined | void>
}

export interface BatchEditorState {
  descriptor: BatchEditDescriptor | null
  drafts: Record<string, Record<string, FieldValue>>
  baselines: Record<string, BatchEditRow>
  preview: BatchEditPreview | null
  cellErrors: Record<string, Record<string, string>>
  cellCodes: Record<string, Record<string, string>>
  conflicts: BatchEditConflict[]
  write: WriteState<BatchEditConflict[]>
  dirtyRowIds: string[]
  dirtyRowCount: number
  dirtyCellCount: number
  hasDraft: boolean
  unavailable?: boolean
  checking?: boolean
  frozen: boolean
}

export interface BatchEditorController {
  getState: () => BatchEditorState
  subscribe: (fn: () => void) => () => void
  sync: (descriptor: BatchEditDescriptor | null | undefined) => void
  cellValue: (rowId: string, fieldKey: string) => FieldValue
  baselineValue: (rowId: string, fieldKey: string) => FieldValue
  isCellDirty: (rowId: string, fieldKey: string) => boolean
  setCell: (rowId: string, fieldKey: string, value: FieldValue) => void
  revertCell: (rowId: string, fieldKey: string) => void
  /** Omit rowIds for all editable rows. An explicit empty scope changes nothing. */
  fillColumn: (fieldKey: string, value: FieldValue, rowIds?: string[]) => number
  discardAll: () => void
  buildRecords: () => BatchEditRecordInput[]
  requestPreview: () => Promise<boolean>
  closePreview: () => void
  applyPreview: () => Promise<boolean>
  resolveConflictRow: (rowId: string, action: 'keep' | 'accept') => void
  reloadAfterUnknown: () => Promise<void>
  checkAgain: () => Promise<void>
  dispose: () => void
}

interface PreviewResponse extends WritePayload, BatchEditPreview {
  conflicts?: BatchEditConflict[]
  errors?: Record<string, string>
  codes?: Record<string, Record<string, string>>
}

interface BatchErrorPayload extends Omit<WritePayload, 'errors'> {
  conflicts?: BatchEditConflict[]
  errors?: unknown
  codes?: Record<string, Record<string, string>>
}

interface ApplyResponse extends WritePayload, BatchEditApplyResult {
  conflicts?: BatchEditConflict[]
  codes?: Record<string, Record<string, string>>
}

function sameScalar(a: FieldValue | undefined, b: FieldValue | undefined): boolean {
  const norm = (v: FieldValue | undefined) => (v === undefined ? null : v)
  return Object.is(norm(a), norm(b))
}

function validPreview(data: BatchEditPreview, records: BatchEditRecordInput[]): boolean {
  if (!Array.isArray(data.rows)) return false
  if (data.rows.length && (typeof data.confirmation !== 'string' || !data.confirmation.trim())) return false
  const submitted = new Map(records.map(record => [record.id, record]))
  for (const row of data.rows) {
    const record = submitted.get(row?.id)
    if (!record || row.revision !== record.revision || !row.changes ||
        typeof row.changes !== 'object' || Array.isArray(row.changes)) return false
    submitted.delete(row.id)
    const changes = Object.entries(row.changes)
    if (!changes.length || changes.some(([key, change]) =>
      !Object.hasOwn(record.values, key) || !change || typeof change !== 'object' || Array.isArray(change) ||
      change.from === undefined || change.to === undefined)) return false
  }
  return true
}

function extractNestedErrors(raw: unknown): Record<string, Record<string, string>> {
  if (!raw || typeof raw !== 'object') return {}
  const out: Record<string, Record<string, string>> = {}
  for (const [rowId, fields] of Object.entries(raw as Record<string, unknown>)) {
    if (fields && typeof fields === 'object' && !Array.isArray(fields)) {
      const map: Record<string, string> = {}
      for (const [k, msg] of Object.entries(fields as Record<string, unknown>)) {
        if (typeof msg === 'string' && msg) map[k] = msg
      }
      if (Object.keys(map).length > 0) out[rowId] = map
    }
  }
  return out
}

function flattenCellErrors(nested: Record<string, Record<string, string>>): Record<string, string> {
  const flat: Record<string, string> = {}
  for (const [rowId, fields] of Object.entries(nested)) {
    for (const [fieldKey, message] of Object.entries(fields)) {
      flat[`${rowId}.${fieldKey}`] = message
    }
  }
  return flat
}

export function batchFillScope(
  rows: ReadonlyArray<BatchEditRowMeta>, editable: string[], selected: string[] | undefined, group: string,
) {
  const allowed = new Set(editable)
  const selection = new Set(selected)
  const groups = new Set<string>()
  const targets: string[] = []
  for (const row of rows) {
    if (!allowed.has(row.id)) continue
    if (row.group) groups.add(row.group)
    if ((!group || row.group === group) && (!selection.size || selection.has(row.id))) targets.push(row.id)
  }
  const candidates = selection.size || rows.filter(row => !group || row.group === group).length
  return { groups: [...groups], targets, skipped: Math.max(0, candidates - targets.length) }
}

export function batchEditRowLabel(row: BatchEditRowMeta): string {
  if (row.label && row.label.trim()) return row.label
  const vals = row.values ?? {}
  for (const candidate of ['sku', 'name', 'title', 'code', 'label']) {
    const v = vals[candidate]
    if (typeof v === 'string' && v.trim()) return v
  }
  return `#${row.id}`
}

// An empty refresh can omit the descriptor entirely. Only a different pair
// of endpoints represents a new resource and needs a new controller.
export function batchEditTarget(edit?: BatchEditDescriptor | null) {
  return edit && JSON.stringify([edit.applyUrl, edit.previewUrl])
}

export function batchRowsUnavailable(state: BatchEditorState, editableRowIds: string[]) {
  if (state.unavailable || !state.descriptor?.columns?.length || !editableRowIds.length) return true
  const visible = new Set(editableRowIds)
  return state.dirtyRowIds.some(id => !visible.has(id))
}

export function formatBatchValue(
  col: BatchEditColumn,
  value: FieldValue | undefined,
  language: Language,
): string {
  if (col.kind === 'select' && typeof value === 'string' && col.choices?.length) {
    const match = col.choices.find(choice => choice.value === value)
    if (match) return localized(language, match.label, match.labels)
  }
  return display(value, language, col.currency, undefined, col.kind)
}

export function createBatchEditor(
  initial: BatchEditDescriptor | null | undefined,
  options: BatchEditorOptions = {},
): BatchEditorController {
  const request: BatchEditorRequestFn = options.request ?? panelRequest
  const engine: WriteEngine<BatchEditConflict[]> = createWriteState<BatchEditConflict[]>({
    collectionUrl: options.collectionUrl ?? initial?.applyUrl ?? '',
    notifyOnOutcome: options.notifyOnOutcome ?? true,
  })

  let descriptor: BatchEditDescriptor | null = initial ?? null
  let drafts: Record<string, Record<string, FieldValue>> = {}
  let baselines: Record<string, BatchEditRow> = {}
  let preview: BatchEditPreview | null = null
  let cellErrors: Record<string, Record<string, string>> = {}
  let cellCodes: Record<string, Record<string, string>> = {}
  let conflicts: BatchEditConflict[] = []
  let unavailable = false
  let checking = false
  let uncertainSubmission: BatchEditDescriptor | undefined
  let refreshEpoch = 0

  const listeners = new Set<() => void>()
  let snapshot: BatchEditorState = buildSnapshot()

  function buildSnapshot(): BatchEditorState {
    const write = engine.getState()
    const dirtyRowIds = Object.keys(drafts)
    let dirtyCellCount = 0
    for (const rowId of dirtyRowIds) {
      dirtyCellCount += Object.keys(drafts[rowId]).length
    }
    return {
      descriptor,
      drafts,
      baselines,
      preview,
      cellErrors,
      cellCodes,
      conflicts,
      write,
      dirtyRowIds,
      dirtyRowCount: dirtyRowIds.length,
      dirtyCellCount,
      hasDraft: dirtyRowIds.length > 0,
      unavailable,
      checking,
      frozen: preview !== null || write.busy || write.phase === 'unknown',
    }
  }

  function emit() {
    snapshot = buildSnapshot()
    for (const fn of listeners) fn()
  }

  const unsubEngine = engine.subscribe(() => {
    emit()
  })

  function editableRow(rowId: string): BatchEditRow | undefined {
    return baselines[rowId] ?? descriptor?.rows?.[rowId]
  }

  function baselineValue(rowId: string, fieldKey: string): FieldValue {
    const row = editableRow(rowId)
    if (!row) return null
    return row.values[fieldKey] ?? null
  }

  function cellValue(rowId: string, fieldKey: string): FieldValue {
    const rowDraft = drafts[rowId]
    if (rowDraft && Object.hasOwn(rowDraft, fieldKey)) return rowDraft[fieldKey]
    return baselineValue(rowId, fieldKey)
  }

  function isCellDirty(rowId: string, fieldKey: string): boolean {
    const rowDraft = drafts[rowId]
    return !!rowDraft && Object.hasOwn(rowDraft, fieldKey)
  }

  function clearRowCellError(rowId: string, fieldKey: string) {
    const rowErr = cellErrors[rowId]
    if (!rowErr) return
    if (!Object.hasOwn(rowErr, fieldKey) && !Object.hasOwn(rowErr, '_form')) return
    const nextErrors = { ...cellErrors }
    const nextRow = { ...rowErr }
    delete nextRow[fieldKey]
    delete nextRow._form
    if (Object.keys(nextRow).length === 0) delete nextErrors[rowId]
    else nextErrors[rowId] = nextRow
    cellErrors = nextErrors

    if (cellCodes[rowId]) {
      const nextCodes = { ...cellCodes }
      const nextRowCodes = { ...nextCodes[rowId] }
      delete nextRowCodes[fieldKey]
      delete nextRowCodes._form
      if (Object.keys(nextRowCodes).length === 0) delete nextCodes[rowId]
      else nextCodes[rowId] = nextRowCodes
      cellCodes = nextCodes
    }
  }

  function sync(next: BatchEditDescriptor | null | undefined) {
    // An Inertia reload delivers the new descriptor through props. The request
    // callback returning void (or failing) is not evidence that a read succeeded.
    const recovering = engine.getState().phase === 'unknown'
    if (recovering && next && (next === descriptor || next === uncertainSubmission ||
        batchEditTarget(next) !== batchEditTarget(uncertainSubmission))) return
    unavailable = Object.entries(drafts).some(([id, fields]) => {
      const row = next?.rows?.[id]
      return row?.id !== id || !row.revision || !row.values || !Array.isArray(next?.columns) ||
        Object.keys(fields).some(key => !Object.hasOwn(row.values, key) || !next.columns.some(column => column.key === key))
    })
    refreshEpoch++
    // Keep the whole draft private and pinned until every edited cell is
    // available again. Never confirm a partial batch or reuse its preview.
    descriptor = next ?? null
    if (unavailable) {
      preview = null
      if (engine.getState().phase === 'previewing') engine.abort()
      engine.setConfirmation(undefined)
      if (recovering) return
    }
    if (!descriptor) {
      if (Object.keys(drafts).length === 0) {
        baselines = {}
        preview = null
        conflicts = []
      }
      emit()
      return
    }
    // Keep pinned baselines for rows currently edited in the local draft.
    const nextBaselines: Record<string, BatchEditRow> = {}
    for (const [id, pinned] of Object.entries(baselines)) {
      if (drafts[id]) nextBaselines[id] = pinned
    }
    baselines = nextBaselines
    if (recovering) {
      // Never borrow the refreshed revision for an older local draft.
      uncertainSubmission = undefined
      engine.acknowledge()
      if (Object.keys(drafts).length) engine.markDirty()
      return
    }
    emit()
  }

  function setCellInternal(rowId: string, fieldKey: string, value: FieldValue): boolean {
    if (!descriptor || preview !== null) return false
    const write = engine.getState()
    if (write.busy || write.phase === 'unknown') return false
    if (!Object.hasOwn(descriptor.rows, rowId)) return false
    const baseRow = baselines[rowId] ?? descriptor.rows[rowId]
    if (!baseRow) return false
    if (!descriptor.columns.some(col => col.key === fieldKey)) return false

    const baseVal = baseRow.values[fieldKey] ?? null
    const nextDrafts = { ...drafts }
    const nextBaselines = { ...baselines }
    const currentRow = { ...(nextDrafts[rowId] ?? {}) }

    if (sameScalar(value, baseVal)) {
      delete currentRow[fieldKey]
      if (Object.keys(currentRow).length === 0) {
        delete nextDrafts[rowId]
        delete nextBaselines[rowId]
      } else {
        nextDrafts[rowId] = currentRow
      }
    } else {
      if (!nextBaselines[rowId]) {
        nextBaselines[rowId] = { id: baseRow.id, revision: baseRow.revision, values: { ...baseRow.values } }
      }
      currentRow[fieldKey] = value
      nextDrafts[rowId] = currentRow
    }

    drafts = nextDrafts
    baselines = nextBaselines
    clearRowCellError(rowId, fieldKey)
    return true
  }

  function finishEdit(fieldKey?: string) {
    if (Object.keys(drafts).length === 0) {
      engine.setConfirmation(undefined)
      if (conflicts.length === 0 && engine.getState().phase !== 'conflict') {
        engine.markClean()
      } else {
        emit()
      }
    } else {
      engine.markDirty(fieldKey)
    }
  }

  function setCell(rowId: string, fieldKey: string, value: FieldValue) {
    if (!setCellInternal(rowId, fieldKey, value)) return
    finishEdit(`${rowId}.${fieldKey}`)
  }

  function revertCell(rowId: string, fieldKey: string) {
    const baseVal = baselineValue(rowId, fieldKey)
    setCell(rowId, fieldKey, baseVal)
  }

  function fillColumn(fieldKey: string, value: FieldValue, rowIds?: string[]): number {
    if (!descriptor || preview !== null) return 0
    const write = engine.getState()
    if (write.busy || write.phase === 'unknown') return 0
    const targets = new Set(rowIds ?? Object.keys(descriptor.rows))
    let touched = 0
    for (const id of targets) {
      if (Object.hasOwn(descriptor.rows, id) && setCellInternal(id, fieldKey, value)) touched++
    }
    if (touched > 0) finishEdit()
    return touched
  }

  function discardAll() {
    if (engine.getState().busy || engine.getState().phase === 'unknown') return
    unavailable = false
    drafts = {}
    baselines = {}
    preview = null
    cellErrors = {}
    cellCodes = {}
    conflicts = []
    engine.reset()
    emit()
  }

  function buildRecords(): BatchEditRecordInput[] {
    if (unavailable) return []
    const out: BatchEditRecordInput[] = []
    for (const [id, values] of Object.entries(drafts)) {
      if (Object.keys(values).length === 0) continue
      const base = baselines[id] ?? descriptor?.rows[id]
      if (!base) continue
      out.push({
        id,
        revision: base.revision,
        values: { ...values },
      })
    }
    return out
  }

  async function runRefresh(reason: BatchEditRefreshReason) {
    if (!options.onRefresh) return
    const request = ++refreshEpoch
    try {
      const fresh = await options.onRefresh(reason)
      if (request === refreshEpoch && fresh !== undefined) sync(fresh)
    } catch {
      // Refresh failure leaves current state intact for manual retry.
    }
  }

  async function requestPreview(): Promise<boolean> {
    if (!descriptor || snapshot.frozen || conflicts.length) return false
    const records = buildRecords()
    if (records.length === 0) return false
    cellErrors = {}
    cellCodes = {}
    conflicts = []
    preview = null

    const outcome = await engine.runPreview<PreviewResponse>(
      async signal => {
        const res = await request<BatchErrorPayload & BatchEditPreview>(descriptor!.previewUrl, {
          method: 'POST',
          body: { records },
          signal,
        })
        const data = (res.data ?? {}) as PreviewResponse & { errors?: unknown }
        const nested = extractNestedErrors(data.errors)
        return {
          status: res.response.status,
          headers: res.response.headers,
          data: {
            ...data,
            errors: flattenCellErrors(nested),
          } as PreviewResponse,
        } as WriteReply<PreviewResponse>
      },
      {
        notifySuccess: false,
        previewError: 'Could not update the preview.',
        verify: data => validPreview(data, records),
        extractConflict: data => Array.isArray(data.conflicts) ? data.conflicts : [],
        onSuccess: (data, staleEdit) => {
          if (staleEdit) {
            preview = null
            engine.setConfirmation(undefined)
            return
          }
          preview = {
            rows: Array.isArray(data.rows) ? data.rows : [],
            unchangedCount: data.unchangedCount ?? 0,
            confirmation: data.confirmation ?? '',
          }
          engine.setConfirmation(preview.confirmation || undefined)
          emit()
        },
        onValidation: (data, staleEdit) => {
          if (staleEdit) return
          const nested: Record<string, Record<string, string>> = {}
          for (const [flatKey, msg] of Object.entries(data.errors ?? {})) {
            const dot = flatKey.indexOf('.')
            if (dot > 0) {
              const rId = flatKey.slice(0, dot)
              const fKey = flatKey.slice(dot + 1)
              nested[rId] = { ...(nested[rId] ?? {}), [fKey]: msg }
            }
          }
          cellErrors = nested
          cellCodes = data.codes ?? {}
          emit()
        },
        onConflict: found => {
          preview = null
          conflicts = found ?? []
          emit()
        },
        onDenied: () => {
          preview = null
          engine.setConfirmation(undefined)
          emit()
          void runRefresh('denied')
        },
      },
    )

    return outcome?.kind === 'ok' && preview !== null
  }

  function closePreview() {
    if (engine.getState().phase === 'previewing') engine.abort()
    if (preview === null) return
    preview = null
    engine.setConfirmation(undefined)
    if (Object.keys(drafts).length > 0 && engine.getState().phase === 'idle') {
      engine.markDirty()
      return
    }
    emit()
  }

  async function applyPreview(): Promise<boolean> {
    if (!descriptor || !preview || !preview.confirmation || preview.rows.length === 0) return false
    const records = buildRecords()
    if (records.length === 0) return false
    const token = preview.confirmation
    const ids = records.map(r => r.id)
    const submitted = descriptor

    const outcome = await engine.runWrite<ApplyResponse>(
      async signal => {
        const res = await request<BatchErrorPayload & BatchEditApplyResult>(submitted.applyUrl, {
          method: 'POST',
          body: { records, confirmation: token },
          signal,
        })
        const data = (res.data ?? {}) as ApplyResponse & { errors?: unknown }
        const nested = extractNestedErrors(data.errors)
        return {
          status: res.response.status,
          headers: res.response.headers,
          data: {
            ...data,
            errors: flattenCellErrors(nested),
          } as ApplyResponse,
        } as WriteReply<ApplyResponse>
      },
      {
        ids,
        verify: data => typeof data.updated === 'number' && data.updated >= 0,
        extractConflict: data => Array.isArray(data.conflicts) ? data.conflicts : [],
        onSuccess: () => {
          unavailable = false
          drafts = {}
          baselines = {}
          preview = null
          cellErrors = {}
          cellCodes = {}
          conflicts = []
          emit()
          void runRefresh('applied')
        },
        onConflict: found => {
          preview = null
          conflicts = found ?? []
          emit()
        },
        onValidation: (data, staleEdit) => {
          preview = null
          if (!staleEdit) {
            const nested: Record<string, Record<string, string>> = {}
            for (const [flatKey, msg] of Object.entries(data.errors ?? {})) {
              const dot = flatKey.indexOf('.')
              if (dot > 0) {
                const rId = flatKey.slice(0, dot)
                const fKey = flatKey.slice(dot + 1)
                nested[rId] = { ...(nested[rId] ?? {}), [fKey]: msg }
              }
            }
            cellErrors = nested
            cellCodes = data.codes ?? {}
          }
          emit()
        },
        onDenied: () => {
          preview = null
          emit()
          void runRefresh('denied')
        },
        onUnknown: () => {
          uncertainSubmission = submitted
          preview = null
          emit()
        },
      },
    )

    if (outcome?.kind === 'error') {
      preview = null
      emit()
    }
    return outcome?.kind === 'ok'
  }

  function resolveConflictRow(rowId: string, action: 'keep' | 'accept') {
    const entry = conflicts.find(c => c.id === rowId)
    if (!entry) return

    const nextBaselines = { ...baselines }
    const nextDrafts = { ...drafts }
    if (descriptor?.rows?.[rowId]) {
      descriptor = {
        ...descriptor,
        rows: {
          ...descriptor.rows,
          [rowId]: { id: entry.id, revision: entry.revision, values: { ...entry.values } },
        },
      }
    }

    if (action === 'accept') {
      delete nextDrafts[rowId]
      delete nextBaselines[rowId]
    } else {
      const rowDraft = { ...(nextDrafts[rowId] ?? {}) }
      for (const [key, val] of Object.entries(rowDraft)) {
        if (sameScalar(val, entry.values[key] ?? null)) {
          delete rowDraft[key]
        }
      }
      if (Object.keys(rowDraft).length === 0) {
        delete nextDrafts[rowId]
        delete nextBaselines[rowId]
      } else {
        nextDrafts[rowId] = rowDraft
        nextBaselines[rowId] = { id: entry.id, revision: entry.revision, values: { ...entry.values } }
      }
    }

    drafts = nextDrafts
    baselines = nextBaselines
    conflicts = conflicts.filter(c => c.id !== rowId)
    if (conflicts.length === 0) {
      engine.resolveConflict(Object.keys(drafts).length > 0)
    }
    emit()
  }

  async function checkAgain() {
    if (checking || snapshot.frozen || !options.onRefresh) return
    checking = true
    emit()
    try {
      await runRefresh('manual')
    } finally {
      checking = false
      emit()
    }
  }

  async function reloadAfterUnknown() {
    if (engine.getState().phase === 'unknown') await runRefresh('unknown')
  }

  function dispose() {
    refreshEpoch++
    unsubEngine()
    engine.abort()
    listeners.clear()
  }

  return {
    getState: () => snapshot,
    subscribe(fn: () => void) {
      listeners.add(fn)
      return () => { listeners.delete(fn) }
    },
    sync,
    cellValue,
    baselineValue,
    isCellDirty,
    setCell,
    revertCell,
    fillColumn,
    discardAll,
    buildRecords,
    requestPreview,
    closePreview,
    applyPreview,
    resolveConflictRow,
    reloadAfterUnknown,
    checkAgain,
    dispose,
  }
}
