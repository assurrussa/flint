import type { Router } from '@inertiajs/core'
import type { GridColumn, GridLayout } from '../datagrid/contract.ts'
import { visibleGridColumns } from '../datagrid/layout.ts'
import type { ListProps, ListRecord } from './contracts.ts'
import { queueCommand } from './operations.ts'
import { beginProgress, notify, readNotification } from './feedback.ts'
import { gridScope } from './gridViews.ts'
import { currentLocale, translate } from './locale.ts'
import { rejectionNotice, requestJSON } from './request.ts'

// Keep selection in this list. The server context binds the principal,
// exact scope and applied filters. Page position, size and sorting may change.
export function exportScope(props: ListProps) {
  if (!props.exportUrl || !props.exportFormats?.length) return
  // Load More can replace only gridScroll, leaving stale top-level permissions.
  // Invalidate both downloads until a full list visit supplies one context again.
  if (props.gridScroll?.data.some(row => !row.exportContext || row.exportContext !== props.exportContext)) return
  return JSON.stringify([gridScope(props), props.exportContext, props.exportFormats,
    props.exportFields, props.exportMaxSelected, Object.entries(props.filters ?? {}).sort()])
}

interface ExportState {
  ids?: Set<string>
  fields?: string[]
  busy: boolean
  message?: string
  error?: boolean
}

export function exportChecks(props: ListProps, ids: Set<string> | undefined, eligible: ListRecord[], selected: ListRecord[]) {
  const page = new Set((ids ? props.gridScroll?.data ?? props.rows ?? [] : eligible).map(row => row.id))
  const checked = ids ?? new Set(selected.map(row => row.id))
  const count = [...page].filter(id => checked.has(id)).length
  return { page, checked, all: count > 0 && count === page.size, some: count > 0 && count < page.size }
}

export function tableExportFields(keys: string[], columns: GridColumn[], layout: GridLayout) {
  // Normalize the entire grid first. A layout with all columns hidden
  // automatically reveals the first one, which must not change this subset.
  const allowed = new Set(keys)
  return visibleGridColumns(columns, layout).map(column => column.key).filter(key => allowed.has(key))
}

export function exportDraft(keys: string[], fields = keys) {
  const selected = new Set(fields)
  return [...fields, ...keys.filter(key => !selected.has(key))].map(key => ({ key, checked: selected.has(key) }))
}

export function moveExportColumn(draft: ReturnType<typeof exportDraft>, index: number, by: number) {
  const next = draft.slice()
  if (next[index] && next[index + by]) next.splice(index + by, 0, ...next.splice(index, 1))
  return next
}

export function exportColumnPreview(chosen: string[], labels: ReadonlyMap<string, string | undefined>) {
  const first = chosen.slice(0, 4).map(key => labels.get(key) ?? key)
  return first.join(', ') + (chosen.length > first.length ? ', …' : '')
}

// Moving a keyed row can blur its button. At a boundary only the opposite
// direction is still enabled, so keep keyboard focus on that same column.
export function focusMovedColumn(button: HTMLButtonElement) {
  if (button.disabled) button.parentElement?.querySelector<HTMLButtonElement>('button:enabled')?.focus()
  else button.focus()
}

function saveFile(file: Blob, name: string) {
  const anchor = document.createElement('a')
  const url = URL.createObjectURL(file)
  try {
    anchor.href = url
    anchor.download = name
    anchor.click()
  } finally {
    // Give the browser time to claim the object URL before dropping our reference.
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }
}

export function createListExport() {
  let state: ExportState = { busy: false }
  const listeners = new Set<() => void>()
  let request: AbortController | undefined
  function update(change: Partial<ExportState>) {
    state = { ...state, message: undefined, error: false, ...change }
    for (const listener of listeners) listener()
  }
  function cancel() {
    if (!request) return
    request.abort()
    request = undefined
    update({ busy: false })
  }
  function toggle(ids: Iterable<string>, checked: boolean, limit: number) {
    if (!state.ids || state.busy) return false
    const next = new Set(state.ids)
    for (const id of ids) {
      if (checked) next.add(id)
      else next.delete(id)
      if (next.size > limit) {
        update({ error: true, message: translate(currentLocale.getState().language, 'Select up to {limit} records.', { limit }) })
        return false
      }
    }
    update({ ids: next })
    return true
  }

  function exportBody(props: ListProps, format: string) {
    const { ids, fields } = state
    if (state.busy || !props.exportFormats?.includes(format) || !exportScope(props) ||
        fields?.length === 0 || ids && (!ids.size || !props.exportMaxSelected || ids.size > props.exportMaxSelected || !props.exportContext)) return
    const body = new URLSearchParams({ format })
    if (ids) {
      body.set('mode', 'selected')
      body.set('ids', JSON.stringify([...ids]))
      body.set('exportContext', props.exportContext!)
    }
    if (fields) body.set('fields', JSON.stringify(fields))
    return body
  }

  const enqueue = queueCommand()
  async function queue(props: ListProps, format: string) {
    const body = exportBody(props, format)
    if (!props.exportQueueUrl || !body) return
    const controller = request = new AbortController()
    const finish = beginProgress()
    update({ busy: true })
    let message: string | undefined
    try {
      message = (await enqueue(props.exportQueueUrl, body, controller.signal))?.message
    } catch {
      message = translate(currentLocale.getState().language, 'Could not queue the operation. Retry the request.')
    } finally {
      finish()
      if (request === controller) {
        request = undefined
        update({ busy: false, error: !!message, message })
        if (message && !state.ids) notify({ type: 'error', message })
      }
    }
  }

  // Only manual selections need an observable response. Full exports use
  // the browser's native download, even with an explicit column order.
  async function download(props: ListProps, format: string) {
    const { ids } = state
    const body = exportBody(props, format)
    if (!ids || !props.exportUrl || !body) return
    const name = props.resource.key + '.' + format
    const controller = request = new AbortController()
    const { signal } = controller
    const finish = beginProgress()
    const { language } = currentLocale.getState()
    update({ busy: true })
    try {
      const { response, data } = await requestJSON(props.exportUrl, 'POST', body, undefined, signal)
      if (signal.aborted) return
      if (!response.ok) {
        const fallback = response.status === 409 ? translate(language, 'No records are available. Refresh your selection.')
          : rejectionNotice(response.status, response.headers)?.message
        update({ error: true, message: readNotification(data.notification)?.message ?? fallback ?? translate(language, 'Could not download the file.') })
        return
      }
      const type = format === 'csv' ? 'text/csv' : 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet'
      const rows = Number(response.headers.get('X-Flint-Export-Rows') ?? NaN)
      const skipped = Number(response.headers.get('X-Flint-Export-Skipped') ?? NaN)
      if (response.redirected || response.headers.get('content-type')?.split(';')[0] !== type ||
        !Number.isInteger(rows) || rows < 1 || !Number.isInteger(skipped) || skipped < 0 || rows + skipped !== ids.size) {
        throw new Error('Unexpected export response')
      }
      const file = await response.blob()
      if (signal.aborted) return
      if (!file.size) throw new Error('Empty export')
      saveFile(file, name)
      update({ message: translate(language, skipped ? 'Exported {rows} of {total}. Skipped {skipped}.' : 'Exported {rows} of {total}.',
        { rows, total: ids.size, skipped }) })
    } catch {
      if (!signal.aborted) update({ error: true, message: translate(language, 'Could not download the file.') })
    } finally {
      finish()
      if (request === controller) {
        request = undefined
        update({ busy: false, message: state.message, error: state.error })
      }
    }
  }
  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    reset() { cancel(); update({ ids: undefined, fields: undefined }) },
    start() { update({ ids: new Set() }) },
    exit() { cancel(); update({ ids: undefined }) },
    clear() { update({ ids: new Set() }) },
    apply(fields: string[]) { if (fields.length) update({ fields }) },
    toggle, download, queue, cancel,
  }
}

export interface ExportControlsProps {
  /** Keep the return target visible if a dialog or selection outlives a resize. */
  revealTools: () => void
  list: ListProps
  exporter: ReturnType<typeof createListExport>
  state: ExportState
  columns: GridColumn[]
  layout: GridLayout
  busy: boolean
}

// Back/Forward can remount the list. Keep just the current visit in memory,
// without putting any IDs into Inertia history, saved views or URLs.
type ListRouter = Pick<Router, 'on'>
const visits = new WeakMap<ListRouter, {
  key: string, exporter: ReturnType<typeof createListExport>, release: () => void
}>()

export function resumeListExport(router: ListRouter, key?: string) {
  const visit = visits.get(router)
  return visit && visit.key === key ? visit.exporter : createListExport()
}

export function keepListExport(router: ListRouter, key: string | undefined, exporter: ReturnType<typeof createListExport>) {
  visits.get(router)?.release()
  if (!key) return
  function leave({ detail: { page } }: { detail: { page: { component: string } } }) {
    if (page.component !== 'Flint/Resources/Index') release()
  }
  const offNavigate = router.on('navigate', leave)
  const offSuccess = router.on('success', leave)
  function release() {
    offNavigate()
    offSuccess()
    visits.delete(router)
  }
  visits.set(router, { key, exporter, release })
}
