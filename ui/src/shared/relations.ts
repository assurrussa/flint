import type { GridSort } from '../datagrid/contract.ts'
import type { Field, FieldChoice, FieldValue, FormProps, ListProps, ListRecord, Values } from './contracts.ts'
import { confirmAction, notifyServer } from './feedback.ts'
import { currentLocale, localized, translate, type Language } from './locale.ts'
import { display, listFilters, pageURL } from './list.ts'
import { recordMediaSource } from './recordDetail.ts'
import { fieldBadge } from './recordActions.ts'
import { requestJSON, rejectionNotice } from './request.ts'

export interface RelationTab {
  key: string
  title: string
  url: string
  count?: number
  createUrl?: string
  attachUrl?: string
  candidatesUrl?: string
  pivotFields?: Field[]
  pivotChoices?: Record<string, FieldChoice[]>
}

export const maxRelationSelection = 100

interface Relations {
  relations: RelationTab[]
  values?: Values
}

export function relationLabel(tab: RelationTab) {
  return tab.count === undefined ? tab.title : tab.title + ' (' + tab.count + ')'
}

async function read<T>(url: string, signal: AbortSignal): Promise<T> {
  const response = await fetch(url, {
    headers: { Accept: 'application/json', 'X-Flint-Locale': currentLocale.getState().language },
    cache: 'no-store', signal,
  })
  if (!response.ok) throw new Error('Cannot load related records')
  return response.json()
}

// Metadata belongs to the open card. Pages and selection belong to individual tabs.
export function createRelations(url?: string) {
  let request: AbortController | undefined
  let refreshValues = false
  let state: Relations & { failed?: boolean } = { relations: [] }
  const listeners = new Set<() => void>()
  async function load(refresh = false) {
    if (!url) return
    // After a write the original record labels are stale. A locale reload
    // may replace even an in-flight refresh, so it must request them too.
    refreshValues ||= refresh
    request?.abort()
    const controller = request = new AbortController()
    try {
      const response = await read<Relations>(refreshValues ? url + '?refresh=1' : url, controller.signal)
      if (controller.signal.aborted) return
      if (!Array.isArray(response.relations)) throw new Error('Missing relations')
      state = response
    } catch {
      if (controller.signal.aborted) return
      state = { relations: [], failed: true }
    }
    listeners.forEach(listener => listener())
  }
  return {
    load,
    refresh: () => load(true),
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
        if (!listeners.size) request?.abort()
      }
    },
  }
}

export interface RelationTableState {
  page?: ListProps
  filters: Record<string, string>
  selected: string[]
  busy: boolean
  writing?: boolean
  error?: string
  pivotErrors?: Record<string, string>
  editingPivot?: ListRecord
  form?: FormProps
}

export function relationRows(page: ListProps, language: Language, editing: boolean, tab?: RelationTab, picker = false) {
  const fields = page.resource.fields.filter(field => field.read && !field.hideOnIndex)
  const pivotFields = !picker && tab?.pivotFields?.length ? tab.pivotFields.filter(pf => pf.read) : []
  return {
    columns: [
      ...fields.map(field => ({
        key: field.key, label: localized(language, field.label, field.labels), sortable: field.sortable,
        image: field.display,
      })),
      ...pivotFields.map(pf => ({
        key: '__pivot:' + pf.key,
        label: localized(language, pf.label, pf.labels),
        sortable: false,
        image: undefined,
      })),
    ],
    rows: (page.rows ?? []).map(row => ({
      ...row,
      badges: Object.fromEntries(fields.filter(field => field.badges).map(field =>
        [field.key, fieldBadge(field, row.values[field.key], language)])),
      downloads: Object.fromEntries(fields.filter(field => field.upload).map(field =>
        [field.key, recordMediaSource(row.values[field.key])])),
      values: {
        ...Object.fromEntries(fields.map(field => [field.key, field.upload || field.display
          ? row.values[field.key] ?? null : display(row.values[field.key], language, field.currency)])),
        ...Object.fromEntries(pivotFields.map(pf => {
          const raw = row.pivot?.[pf.key]
          const choiceLabel = raw != null && tab?.pivotChoices?.[pf.key]?.find(c => c.value === String(raw))?.label
          return ['__pivot:' + pf.key, choiceLabel || display(raw, language)]
        })),
      },
      actions: !editing ? [] : [
        ...(row.editUrl ? [{ key: 'edit', label: translate(language, 'Edit') }] : []),
        ...(row.pivotUrl ? [{ key: 'pivot', label: translate(language, 'Edit pivot') }] : []),
        ...(row.detachUrl ? [{ key: 'detach', label: translate(language, 'Detach') }] : []),
      ],
    })),
    filters: listFilters(page, language),
  }
}

export function createRelationTable(url: string, saved: () => void) {
  let state: RelationTableState = { filters: {}, selected: [], busy: false }
  const listeners = new Set<() => void>()
  let pending: AbortController | undefined
  let opening: AbortController | undefined
  let currentUrl = url
  let timer: ReturnType<typeof setTimeout> | undefined

  function show(patch: Partial<RelationTableState>) {
    state = { ...state, ...patch }
    listeners.forEach(listener => listener())
  }

  function cancel() {
    clearTimeout(timer)
    opening?.abort()
    opening = undefined
    pending?.abort()
  }

  async function load(target = currentUrl) {
    if (state.writing) return
    cancel()
    const controller = pending = new AbortController()
    show({ busy: true, error: undefined })
    try {
      const page = await read<ListProps>(target, controller.signal)
      if (controller.signal.aborted) return
      if (!page.resource) throw new Error('Invalid table')
      if (page.gridPager?.refresh && page.gridPager.refresh !== target && !page.rows?.length) {
        return void load(page.gridPager.refresh)
      }
      currentUrl = target
      const selected = state.selected.filter(id => !page.rows?.some(row => row.id === id && !row.canAttach))
      show({ page, filters: page.filters ?? {}, busy: false, selected })
    } catch {
      if (controller.signal.aborted) return
      // The search and filter controls disappear with the failed page.
      // Reload must still work when the server rejected the query itself.
      currentUrl = url
      show({ busy: false, page: undefined, filters: {}, selected: [], error: 'Could not load related records.' })
    }
  }

  function apply(sort?: GridSort) {
    const page = state.page
    if (page) void load(pageURL({ ...page, resource: { ...page.resource, url }, filters: state.filters, sort: sort ?? page.sort }))
  }

  function filter(key: string, value: string, search = false) {
    if (state.writing) return
    const filters = { ...state.filters }
    if (value) filters[key] = value
    else delete filters[key]
    cancel()
    show({ filters, busy: false })
    if (search) timer = setTimeout(apply, 300)
  }

  async function open(target: string) {
    if (state.busy) return
    cancel()
    const controller = opening = new AbortController()
    show({ busy: true, error: undefined })
    try {
      const form = await read<FormProps>(target, controller.signal)
      if (controller.signal.aborted) return
      if (!form.resource || !form.submitUrl) throw new Error('Invalid related form')
      show({ form, busy: false })
    } catch {
      if (!controller.signal.aborted) show({ busy: false, error: 'Could not load related records.' })
    } finally {
      if (opening === controller) opening = undefined
    }
  }

  function refresh() {
    show({ form: undefined, selected: [] })
    saved()
    if (listeners.size) void load()
  }

  async function write(target: string, method: 'DELETE' | 'POST' | 'PATCH', body?: Record<string, unknown>) {
    if (state.busy || !listeners.size) return false
    cancel()
    show({ busy: true, writing: true, error: undefined, pivotErrors: undefined })
    const outcome = await requestJSON<{ saved: boolean; errors?: Record<string, string>; notification?: unknown }>(
      target, method, body,
    ).catch(() => undefined)
    if (!listeners.size) return false
    if (!outcome?.response.ok || !outcome.data.saved) {
      const notice = rejectionNotice(outcome?.response.status ?? 0, outcome?.response.headers)
      const formErr = outcome?.data?.errors?._form
      show({
        busy: false, writing: false,
        pivotErrors: outcome?.data?.errors,
        error: formErr ?? (outcome?.data?.errors ? undefined : notice?.message ?? 'The operation could not be completed.'),
      })
      return false
    }
    notifyServer(outcome.data.notification)
    show({ busy: false, writing: false, editingPivot: undefined, pivotErrors: undefined })
    if (method === 'POST') saved()
    else refresh()
    return true
  }

  return {
    load, apply, filter, open, refresh,
    // Hidden tabs keep their page and filters, but a late form response
    // must not open a modal above a different tab.
    deactivate() {
      if (!opening) return
      cancel()
      show({ busy: false })
    },
    closeForm: () => show({ form: undefined }),
    closePivot: () => show({ editingPivot: undefined, pivotErrors: undefined }),
    reset: () => { show({ filters: {} }); apply() },
    select(id: string) {
      if (!state.page?.rows?.some(row => row.id === id && row.canAttach)) return
      if (state.selected.length >= maxRelationSelection && !state.selected.includes(id)) return
      show({ selected: state.selected.includes(id) ? state.selected.filter(key => key !== id) : [...state.selected, id] })
    },
    attach(target: string, pivot?: Record<string, FieldValue>) {
      if (!state.selected.length) return
      const payload: Record<string, unknown> = { ids: state.selected }
      if (pivot && Object.keys(pivot).length > 0) payload.pivot = pivot
      return write(target, 'POST', payload)
    },
    updatePivot(target: string, pivot: Record<string, FieldValue>) {
      return write(target, 'PATCH', { pivot })
    },
    async action(row: ListRecord, key: string) {
      if (key === 'edit' && row.editUrl) return open(row.editUrl)
      if (key === 'pivot' && row.pivotUrl) {
        show({ editingPivot: row, pivotErrors: undefined })
        return
      }
      if (key !== 'detach' || !row.detachUrl) return
      const { language } = currentLocale.getState()
      if (await confirmAction({
        title: translate(language, 'Detach record {id}?', { id: row.id }),
        message: translate(language, 'The record itself will be kept.'),
        confirmLabel: translate(language, 'Detach'), cancelLabel: translate(language, 'Cancel'),
      })) await write(row.detachUrl, 'DELETE')
    },
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
        if (!listeners.size) cancel()
      }
    },
  }
}
