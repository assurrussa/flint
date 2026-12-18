import type { Router } from '@inertiajs/core'

import type { GridAction, GridColumn, GridProps, GridRow } from '../datagrid/contract.ts'
import { confirmAction, notify } from './feedback.ts'
import { rowActionIcons } from './icons.ts'
import { currentLocale, translate } from './locale.ts'
import { panelRequest } from './panelRequest.ts'
import { classifyWriteReply } from './writeState.ts'

interface Action extends GridAction {
  url: string
  method?: 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: Record<string, string>
  confirm?: string
  success?: string
}

interface Row extends GridRow {
  actions?: Action[]
}

export function rowControls(row: Row) {
  return row.actions?.map(action => {
    const icon = Object.hasOwn(rowActionIcons, action.key)
      ? rowActionIcons[action.key as keyof typeof rowActionIcons] : undefined
    const danger = action.method === 'DELETE' || action.key === 'delete'
    const style = icon
      ? 'flint-list-action' + (danger ? ' flint-list-action-danger' : '')
      : 'flint-button ' + (danger ? 'flint-button-danger' : 'flint-button-secondary')
    return { action, icon, style, attrs: icon ? { 'aria-label': action.label, title: action.label } : {} }
  })
}

export interface StandaloneGrid {
  title: string
  columns: GridColumn[]
  rows: Row[]
  links?: Action[]
  previous?: string
  next?: string
  emptyLabel: string
}

export function gridLinks(grid: StandaloneGrid) {
  return grid.links?.map((link, index) => {
    const icon = link.key === 'new' || link.key === 'create' ? 'plus' : link.key === 'trash' ? 'trash' : undefined
    const style = index || icon === 'trash' ? 'flint-button flint-button-secondary' : 'flint-button'
    return { ...link, icon, style } as const
  })
}

export function gridProps(grid: StandaloneGrid, t: (text: string) => string): GridProps<Row> {
  const { columns, rows, previous, next } = grid
  return {
    columns, rows: rows ?? [], label: grid.title, emptyLabel: grid.emptyLabel,
    actionsLabel: t('Actions'), summaryFields: columns.map(column => column.key), translate: t,
    pager: previous || next ? { previous, next } : undefined,
    paginationLabel: t('Pagination'), previousLabel: t('Previous'), nextLabel: t('Next'),
  }
}

export interface GridState {
  busy: boolean
  error?: string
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
    try {
      if (action.confirm && !await confirmAction({
        title: action.confirm, confirmLabel: action.label, danger: action.method === 'DELETE',
        trigger: trigger instanceof HTMLElement ? trigger : undefined,
      })) return
      if (signal.aborted) return
      update({ busy: true })
      const { response } = await panelRequest(action.url, { method: action.method, body: action.body, signal })
      if (signal.aborted) return
      const result = classifyWriteReply(response)
      if (result.kind !== 'ok') {
        if (result.kind === 'conflict') error = t('The record changed. Reload the list.')
        else if (result.kind === 'unknown') error = t('The result could not be confirmed. Check the record before retrying.')
        else error = ('notice' in result && result.notice?.message) || t('The operation could not be completed.')
        return
      }
      if (action.success) notify({ type: 'success', message: action.success })
      error = t('Saved. Reload the list to see the changes.')
      await new Promise<void>(resolve => router.reload({
        onSuccess: () => { error = undefined },
        onFinish: () => resolve(),
        onHttpException: () => false, onNetworkError: () => false,
      }))
    } catch {
      error ??= t('The result could not be confirmed. Check the record before retrying.')
    } finally {
      pending = undefined
      if (!signal.aborted) update({ busy: false, error })
    }
  }

  return {
    run,
    refresh: () => router.visit(window.location.href, { replace: true }),
    dispose: () => pending?.abort(),
  }
}
