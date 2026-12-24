import type { Router } from '@inertiajs/core'

import type { GridAction, GridColumn, GridProps, GridRow, GridSort, GridSummaryItem, GridPagerData } from '../datagrid/contract.ts'
import type { Filter, Localized } from './contracts.ts'
import { rowActionTrigger } from './disclosure.ts'
import { confirmAction, notify } from './feedback.ts'
import { display } from './gridValue.ts'
import { hostReply } from './hostReply.ts'
import { iconName, rowActionIcons } from './icons.ts'
import { currentLocale, localizedTitle, translate, type Language } from './locale.ts'
import { panelRequest } from './panelRequest.ts'
import { readAfterWrite } from './visit.ts'
import { afterToolbarReset, type ToolbarControl } from './toolbarFocus.ts'
import { classifyWriteReply } from './writeState.ts'

interface Action extends GridAction {
  url: string
  icon?: string
  overflow?: boolean
  method?: 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: Record<string, string>
  confirm?: string
  success?: string
}

interface Row extends GridRow {
  actions?: Action[]
}

type Translate = (text: string) => string

export function rowControlGroups(row: Row, t: Translate) {
  const controls = (row.actions ?? []).map(action => {
    const icon = iconName(action.icon) ?? (Object.hasOwn(rowActionIcons, action.key)
      ? rowActionIcons[action.key as keyof typeof rowActionIcons] : undefined)
    const label = t(action.label)
    const danger = action.method === 'DELETE' || action.key === 'delete'
    const style = 'flint-list-action' + (danger ? ' flint-list-action-danger' : '')
    const overflow = !icon || !!action.overflow
    return { action, icon, label, style, overflow, attrs: {
      ...(icon && { 'aria-label': label, title: action.tooltip ? undefined : label }),
      ...(action.tooltip && { 'data-flint-tooltip': t(action.tooltip) }),
    } }
  })
  return [false, true].map(overflow => ({
    overflow, controls: controls.filter(control => control.overflow === overflow),
  })).filter(group => group.controls.length)
}

export interface StandaloneGrid {
  tooltip?: string
  title: string
  titles?: Localized
  description?: string
  summaryFields?: string[]
  summaries?: Record<string, GridSummaryItem[]>
  columns: (GridColumn & { format?: 'datetime' | 'timestamp' })[]
  searchable?: boolean
  filters?: Filter[]
  selection?: {
    url: string
    search?: string
    filters?: Record<string, string>
    sort?: string
    desc?: boolean
    pageSize?: number
  }
  pageSizes?: number[]
  numbers?: GridPagerData['links']
  reset?: string
  rows: Row[]
  links?: Action[]
  previous?: string
  next?: string
  emptyLabel: string
}

export function gridLinks(grid: StandaloneGrid, t: Translate) {
  return grid.links?.map((link, index) => {
    const icon = iconName(link.icon) ?? (link.key === 'new' || link.key === 'create' ? 'plus' : link.key === 'trash' ? 'trash' : undefined)
    const style = index || icon === 'trash' || icon === 'back' ? 'flint-button flint-button-secondary' : 'flint-button'
    return { ...link, label: t(link.label), icon, style } as const
  })
}

// The host supplies the public selection. Never copy unrelated query
// parameters from location or from an unsubmitted control.
function changeSelection(grid: StandaloneGrid, changes: Record<string, string>) {
  if (!grid.selection?.url) return ''
  const { pathname, searchParams: params } = new URL(grid.selection.url, 'https://panel.invalid')
  params.delete('cursor')
  params.delete('page')
  for (const [key, value] of Object.entries(changes)) {
    if (value) params.set(key, value)
    else params.delete(key)
  }
  params.sort()
  return params.size ? pathname + '?' + params : pathname
}

export function visitGrid(router: Pick<Router, 'visit'>, url: string, control?: ToolbarControl, filterIndex?: number) {
  if (!url) return
  if (!control) return router.visit(url)
  router.visit(url, {
    onBeforeUpdate: afterToolbarReset(page => {
      const grid = page.props.grid as StandaloneGrid | undefined
      if (page.component === 'Flint/Grid' && grid?.selection?.url.split('?')[0] === url.split('?')[0]) return grid
    }, control, filterIndex),
  })
}

export function gridControls(grid: StandaloneGrid, t: Translate) {
  const values = grid.selection?.filters ?? {}
  const fields = (grid.filters ?? []).map(field => ({
    ...field,
    kind: field.inputType === 'date' ? 'date' : field.kind === 'checkbox' ? 'toggle' : field.kind,
    label: t(field.label),
    choices: field.choices?.map(choice => ({ ...choice, label: t(choice.label) })),
  }))
  const applied = fields.filter(field => values[field.key]).map(({ key, kind, label, choices }) => {
    const raw = values[key]!
    let value = raw
    if (kind === 'toggle') value = raw === 'true' ? t('Yes') : raw === 'false' ? t('No') : raw
    else if (kind === 'multiselect') {
      value = raw.split(',').filter(Boolean).map(item => choices?.find(choice => choice.value === item)?.label ?? item).join(', ')
    } else if (choices) {
      value = choices.find(choice => choice.value === raw)?.label ?? raw
    }
    return { key, label, value }
  })
  return {
    fields, values, applied, search: grid.selection?.search ?? '',
    searchURL: (term: string) => changeSelection(grid, { 'filter.search': term.trim() }),
    sortURL: (sort: GridSort) => changeSelection(grid, {
      sort: (sort.direction === 'descending' ? '-' : '') + sort.key,
    }),
    removeURL: (key: string) => changeSelection(grid, { ['filter.' + key]: '' }),
    filterURL: (data?: FormData) => changeSelection(grid, Object.fromEntries(fields.map(field => {
      const key = 'filter.' + field.key
      return [key, String(data?.get(key) ?? '').trim()]
    }))),
  }
}

function emptyLabel(grid: StandaloneGrid) {
  if (grid.reset) return 'No records on this page.'
  const filtered = Object.values(grid.selection?.filters ?? {}).some(Boolean)
  if (grid.selection?.search) return filtered ? 'No records match this search and these filters.' : 'No results for this search.'
  return filtered ? 'No records match these filters.' : grid.emptyLabel
}

export function gridProps(grid: StandaloneGrid, language: Language, t: Translate) {
  const { columns, rows, previous, next, numbers, selection } = grid
  const sizes = grid.pageSizes?.map(size => ({ size, url: changeSelection(grid, { perPage: String(size) }) }))
  const pager = previous || next || numbers?.length || grid.reset || sizes?.length
    ? { previous, next, first: grid.reset, links: numbers, sizes, pageSize: selection?.pageSize } : undefined
  return {
    columns: columns.map(column => ({ ...column, label: t(column.label), ...(column.tooltip && { tooltip: t(column.tooltip) }) })),
    rows: (rows ?? []).map(row => ({
      ...row, values: Object.fromEntries(columns.map(({ key, format }) =>
        [key, display(Object.hasOwn(row.values, key) ? row.values[key] : null, language, undefined, undefined, format)])),
    })),
    ...(grid.summaries && Object.keys(grid.summaries).length ? { summaries: grid.summaries } : {}),
    label: localizedTitle(language, grid), emptyLabel: t(emptyLabel(grid)),
    actionsLabel: t('Actions'), summaryFields: grid.summaryFields?.length ? grid.summaryFields : columns.map(column => column.key), translate: t,
    sort: selection?.sort ? { key: selection.sort, direction: selection.desc ? 'descending' : 'ascending' } : undefined,
    pager,
    sizeLabel: t('Rows per page'), restartLabel: t('Back to results'),
    paginationLabel: t('Pagination'), previousLabel: t('Previous'), nextLabel: t('Next'),
  } satisfies GridProps<Row>
}

// Follow at most one recovery link supplied by a freshly accepted list. The
// second visit only reads data, even when the original action was a DELETE.
async function refreshRows(router: Pick<Router, 'reload' | 'visit'>, signal: AbortSignal) {
  let reset: string | undefined
  const source = window.location.href
  const fresh = await readAfterWrite(options => router.reload({
    ...options,
    onSuccess: page => {
      reset = (page?.props?.grid as StandaloneGrid | undefined)?.reset
      return options.onSuccess?.(page)
    },
  }))
  if (!fresh || signal.aborted || !reset || source !== window.location.href) return fresh
  const url = reset
  return readAfterWrite(options => router.visit(url, {
    ...options, replace: true, preserveScroll: true, preserveState: true,
  }))
}

export interface GridState {
  busy: boolean
  error?: string
  saved?: boolean
}

// Keep the action locked until the server supplies fresh rows and permissions.
export function gridActions(router: Pick<Router, 'reload' | 'visit'>, update: (state: GridState) => void) {
  let pending: AbortController | undefined

  async function run(action: Action, trigger: EventTarget | null) {
    if (pending || !action.method) return
    pending = new AbortController()
    const { signal } = pending
    const t = (key: string) => translate(currentLocale.getState().language, key)
    let error: string | undefined
    let saved = false
    try {
      if (action.confirm && !await confirmAction({
        title: t(action.confirm), confirmLabel: t(action.label), danger: action.method === 'DELETE',
        trigger: trigger instanceof HTMLElement ? rowActionTrigger(trigger) : undefined,
      })) return
      if (signal.aborted) return
      update({ busy: true })
      const { response, data } = await panelRequest(action.url, { method: action.method, body: action.body, signal })
      if (signal.aborted) return
      const result = classifyWriteReply({
        status: response.status, headers: response.headers, data: hostReply(response.status, data),
      })
      if (result.kind !== 'ok') {
        if (result.kind === 'conflict' || result.kind === 'validation') error = t(result.data.message || 'Check the submitted fields.')
        else if (result.kind === 'unknown') error = t('The result could not be confirmed. Check the record before retrying.')
        else error = ('notice' in result && result.notice?.message) || t('The operation could not be completed.')
        return
      }
      saved = true
      const fresh = await refreshRows(router, signal)
      if (!fresh) error = t('Saved. Reload the list to see the changes.')
      else if (action.success && !signal.aborted) notify({ type: 'success', message: t(action.success) })
    } catch {
      error ??= t('The result could not be confirmed. Check the record before retrying.')
    } finally {
      pending = undefined
      if (!signal.aborted) update({ busy: false, error, saved })
    }
  }

  return {
    run,
    refresh: () => router.visit(window.location.href, { replace: true }),
    dispose: () => pending?.abort(),
  }
}
