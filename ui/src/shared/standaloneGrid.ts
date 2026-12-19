import type { Router } from '@inertiajs/core'

import type { GridAction, GridColumn, GridProps, GridRow } from '../datagrid/contract.ts'
import type { Localized } from './contracts.ts'
import { rowActionTrigger } from './disclosure.ts'
import { confirmAction, notify } from './feedback.ts'
import { hostReply } from './hostReply.ts'
import { iconName, rowActionIcons } from './icons.ts'
import { currentLocale, localizedTitle, translate, type Language } from './locale.ts'
import { panelRequest } from './panelRequest.ts'
import { readAfterWrite } from './visit.ts'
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
    return { action, icon, label, style, overflow, attrs: icon ? { 'aria-label': label, title: label } : {} }
  })
  return [false, true].map(overflow => ({
    overflow, controls: controls.filter(control => control.overflow === overflow),
  })).filter(group => group.controls.length)
}

export interface StandaloneGrid {
  title: string
  titles?: Localized
  columns: GridColumn[]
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

export function gridProps(grid: StandaloneGrid, language: Language, t: Translate) {
  const { columns, rows, previous, next } = grid
  return {
    columns: columns.map(column => ({ ...column, label: t(column.label) })),
    rows: rows ?? [], label: localizedTitle(language, grid), emptyLabel: t(grid.emptyLabel),
    actionsLabel: t('Actions'), summaryFields: columns.map(column => column.key), translate: t,
    pager: previous || next ? { previous, next } : undefined,
    paginationLabel: t('Pagination'), previousLabel: t('Previous'), nextLabel: t('Next'),
  } satisfies GridProps<Row>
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
      const fresh = await readAfterWrite(options => router.reload(options))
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
