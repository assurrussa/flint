import type { Router } from '@inertiajs/core'
import type { GridSort } from '../datagrid/contract.ts'

import type { BulkUpdateAction, DiagnosticDetails, EditorValue, FailureDetails, FieldValue, ListProps, ListRecord, RecordData, Resource, RowAction } from './contracts.ts'
import { confirmAction, notifyServer, readNotification, type Notification } from './feedback.ts'
import { currentLocale, feedbackMessage, translate, type Language } from './locale.ts'
import { rejectionNotice, requestJSON } from './request.ts'

export function resourceFilters(resource: Resource) {
  return resource.filters ?? resource.fields.filter(field => field.filter)
}

export function resourceSearch(resource: Resource) {
  return resource.filters?.find(field => field.kind === 'search')
}

export function listSearchFilters(filters: Record<string, string>, key: string, value: string) {
  const next = { ...filters }
  const term = value.trim()
  if (term) next[key] = term
  else delete next[key]
  return next
}

export function filterValues(form: HTMLFormElement, sort?: GridSort, size?: number, view?: string) {
  const filters: Record<string, string> = sort ? { sort: sortValue(sort) } : {}
  if (view) filters.view = view
  if (size !== undefined) filters.perPage = String(size)
  new FormData(form).forEach((value, key) => {
    if (typeof value === 'string' && value !== '') filters[key] = value
  })
  return filters
}

function sortValue(sort: GridSort) {
  return sort.direction === 'descending' ? '-' + sort.key : sort.key
}

type ListLocation = Pick<ListProps, 'resource' | 'filters' | 'sort'> & Partial<Pick<ListProps, 'gridPager' | 'pageSize'>>

export function selectedPageSize(props: ListLocation) {
  return props.gridPager?.sizes?.length ? props.pageSize : undefined
}

export function pageURL(props: ListLocation, view?: string) {
  const params = new URLSearchParams()
  if (view) params.set('view', view)
  const size = selectedPageSize(props)
  if (size !== undefined) params.set('perPage', String(size))
  if (props.sort) params.set('sort', sortValue(props.sort))
  for (const [key, value] of Object.entries(props.filters ?? {})) {
    params.set(`filter.${key}`, value)
  }
  return params.size ? `${props.resource.url}?${params}` : props.resource.url
}

export function formQuerySuffix({ formQuery, gridScroll }: Pick<ListProps, 'formQuery' | 'gridScroll'>, visibleSearch = globalThis.location?.search) {
  if (!formQuery) return ''
  if (!gridScroll || visibleSearch === undefined) return '?' + formQuery

  // InfiniteScroll keeps the address of the first visible page while it appends batches.
  const params = new URLSearchParams(formQuery)
  const visible = new URLSearchParams(visibleSearch)
  const position = ['page', 'cursor']
  // Preserve the server's exact key order and escaping across form redirects.
  if (position.every(key => params.get(key) === visible.get(key))) return '?' + formQuery
  for (const key of position) {
    params.delete(key)
    const value = visible.get(key)
    if (value) params.set(key, value)
  }
  params.sort()
  return params.size ? '?' + params : ''
}

type ListRouter = Pick<Router, 'get' | 'reload'>
type RefreshResult = { status: 'loaded' | 'failed' | 'cancelled', notification?: Notification, details?: FailureDetails }

function refreshList(router: ListRouter, props: ListProps, isActive: () => boolean, explicit = false) {
  return new Promise<RefreshResult>(resolve => {
    let result: RefreshResult = { status: 'failed' }
    let correctingPage = false
    let accepted = false
    const source = window.location.href

    const handlers: NonNullable<Parameters<Router['reload']>[0]> = {
      headers: explicit ? { 'X-Flint-Refresh': '1', 'X-Flint-Locale': currentLocale.getState().language } : {},
      // An ignored async visit can still call onSuccess with the current page.
      onBeforeUpdate: () => { accepted = isActive() && window.location.href === source },
      onCancel: () => { result = { status: 'cancelled' } },
      onNetworkError: () => false,
      onHttpException: response => {
        // An explicit table reload keeps the last readable page in place on failure.
        const page = response.data as { props?: { error?: FailureDetails }, flash?: { flintDiagnostic?: DiagnosticDetails, notification?: unknown } } | null
        const error = page?.props?.error
        result = {
          status: 'failed',
          notification: readNotification(page?.flash?.notification),
          details: { requestId: error?.requestId ?? response.headers['x-request-id'], diagnostic: page?.flash?.flintDiagnostic },
        }
        return false
      },
    }
    router.reload({
      ...handlers,
      showProgress: true,
      reset: props.gridScroll ? ['gridScroll'] : [],
      onSuccess: ({ props: fresh, flash }) => {
        if (!accepted || !isActive()) {
          result = { status: 'cancelled' }
          return
        }
        if (typeof fresh.page !== 'number' || typeof fresh.total !== 'number' ||
            typeof fresh.pageSize !== 'number' || fresh.pageSize <= 0) return
        const refresh = (fresh.gridPager as ListProps['gridPager'])?.refresh
        if (!refresh) {
          result = { status: 'loaded', notification: readNotification(flash?.notification ?? fresh.refreshNotification) }
          return
        }

        correctingPage = true
        accepted = false
        router.get(refresh, {}, {
          ...handlers,
          replace: true,
          preserveScroll: true,
          preserveState: true,
          onSuccess: ({ props: corrected, flash }) => {
            if (!accepted || !isActive()) result = { status: 'cancelled' }
            else if (!(corrected.gridPager as ListProps['gridPager'])?.refresh) result = { status: 'loaded', notification: readNotification(flash?.notification ?? corrected.refreshNotification) }
          },
          onFinish: () => resolve(result),
        })
      },
      onFinish: () => {
        if (!correctingPage) resolve(result)
      },
    })
  }).catch((): RefreshResult => ({ status: 'failed' }))
}

interface ListState {
  busy: boolean
  error: boolean
  message: string
  needsRefresh: boolean
  conflict?: { before: ListRecord, current: RecordData }
}

const refreshError = 'Could not refresh the list.'
const unknownDelete = 'The result could not be confirmed. Check the record before retrying.'

export function confirmRecordRemoval(resource: Resource, record?: RecordData, trigger?: HTMLElement) {
  const nameField = resource.fields.find(field => field.read && field.key === 'name')
    ?? resource.fields.find(field => field.read && field.key === 'title')
  const value = nameField && record?.values[nameField.key]
  const name = typeof value === 'string' ? value.trim() : ''
  const { language } = currentLocale.getState()
  return confirmAction({
    title: name
      ? translate(language, resource.softDelete ? 'Move “{name}” to trash?' : 'Delete “{name}”?', { name })
      : translate(language, resource.softDelete ? 'Move this record to trash?' : 'Delete this record?'),
    confirmLabel: translate(language, resource.softDelete ? 'Move to trash' : 'Delete'),
    cancelLabel: translate(language, 'Cancel'),
    danger: true,
    trigger,
  })
}

export function recordChanges(resource: Resource, conflict: ListState['conflict']) {
  if (!conflict) return []
  const { before, current } = conflict
  return resource.fields.filter(({ read, hideOnIndex, key }) =>
    read && !hideOnIndex && Object.hasOwn(before.values, key) && Object.hasOwn(current.values, key) &&
    !Object.is(before.values[key], current.values[key]))
}

export function createListActions(router: ListRouter) {
  const listeners = new Set<() => void>()
  let state: ListState = { busy: false, error: false, message: '', needsRefresh: false }
  let confirming = false

  function update(patch: Partial<ListState>) {
    state = { ...state, ...patch }
    for (const listener of listeners) listener()
  }

  async function refresh(props: ListProps) {
    if (state.busy) return
    update({ busy: true, error: false, message: '', conflict: undefined })
    const source = window.location.href
    const result = await refreshList(router, props, () => listeners.size > 0, true)
    update({ busy: false, needsRefresh: result.status !== 'loaded' && state.needsRefresh })
    if (!listeners.size || result.status === 'failed' && window.location.href !== source) return
    if (result.status === 'loaded') {
      notifyServer(result.notification)
    } else if (result.status === 'failed') {
      const notice = result.notification ?? feedbackMessage(refreshError)
      update({ error: true, message: notice?.message ?? refreshError })
      notifyServer(notice, result.details)
    }
  }

  async function confirmRemove(props: ListProps, row: ListRecord, trigger?: HTMLElement) {
    if (confirming || !row.deleteUrl || state.busy || state.needsRefresh) return
    confirming = true
    const source = window.location.href
    try {
      if (await confirmRecordRemoval(props.resource, row, trigger) && window.location.href === source && listeners.size > 0) {
        await remove(props, row)
      }
    } finally {
      confirming = false
    }
  }

  function remove(props: ListProps, row: ListRecord) {
    const partialMessage = props.resource.softDelete ? 'Record moved to trash. Could not refresh the list.' : 'Record deleted. Could not refresh the list.'
    return mutate(props, row.deleteUrl, 'DELETE', { revision: row.revision }, partialMessage, row)
  }

  function restore(props: ListProps, row: ListRecord) {
    return mutate(props, row.restoreUrl, 'PATCH', { revision: row.revision }, 'Record restored. Could not refresh the list.', row)
  }

  function runAction(props: ListProps, row: ListRecord, action: BulkUpdateAction) {
    if (!row.revision || !row.rowActions?.some(item => item.url === action.url)) return
    return mutate(props, action.url, 'POST', { revision: row.revision }, 'Record updated. Could not refresh the list.', row)
  }

  async function confirmTrashSelected(props: ListProps, rows: ListRecord[], trigger?: HTMLElement) {
    const records = rows.filter(row => row.deleteUrl && row.revision).map(({ id, revision }) => ({ id, revision }))
    if (!records.length || !props.bulkTrashUrl || confirming || state.busy || state.needsRefresh) return
    confirming = true
    const source = window.location.href
    const { language } = currentLocale.getState()
    try {
      const confirmed = await confirmAction({
        title: translate(language, 'Move selected records to trash?'),
        confirmLabel: translate(language, 'Move to trash'),
        cancelLabel: translate(language, 'Cancel'),
        danger: true,
        trigger,
      })
      if (confirmed && window.location.href === source && listeners.size > 0) {
        await mutate(props, props.bulkTrashUrl, 'POST', { records }, 'Selected records moved to trash. Could not refresh the list.')
      }
    } finally {
      confirming = false
    }
  }

  function restoreSelected(props: ListProps, rows: ListRecord[]) {
    if (!rows.length) return
    return mutate(props, props.bulkRestoreUrl, 'POST', { records: rows.map(({ id, revision }) => ({ id, revision })) },
      'Records restored. Could not refresh the list.')
  }

  function updateSelected(props: ListProps, action: BulkUpdateAction, rows: ListRecord[]) {
    if (!rows.length) return
    return mutate(props, action.url, 'POST', { records: rows.map(({ id, revision }) => ({ id, revision })) },
      'Selected records updated. Could not refresh the list.')
  }

  async function mutate(props: ListProps, url: string | undefined, method: 'DELETE' | 'PATCH' | 'POST', body: unknown, partialMessage: string, row?: ListRecord) {
    if (!url || state.busy || state.needsRefresh) return

    const source = window.location.href
    const ownsPage = () => window.location.href === source && listeners.size > 0
    update({ busy: true, error: false, message: '', conflict: undefined })
    try {
      const { response, data } = await requestJSON<{ location: string, record: RecordData, errors: Record<string, string> }>(url, method, body)
      const details = { diagnostic: ownsPage() ? data.diagnostic : undefined, requestId: data.requestId }
      if (!ownsPage()) {
        if (response.ok && data.location === props.resource.url) notifyServer(data.notification)
        return
      }
      if (response.ok && data.location !== props.resource.url || response.status >= 500) {
        const notice = feedbackMessage(unknownDelete)
        update({ error: true, message: notice?.message ?? unknownDelete, needsRefresh: true })
        notifyServer(notice, details)
        return
      }
      if (!response.ok && response.status !== 403 && response.status !== 404 && response.status !== 409) {
        let notice = readNotification(data.notification) ?? rejectionNotice(response.status)
        if (response.status === 422 && data.errors && typeof data.errors === 'object') {
          const first = Object.values(data.errors).find(value => typeof value === 'string' && value.trim())
          if (first) notice = { ...notice, type: 'error', message: first }
        }
        update({ error: true, message: notice?.message ?? 'The operation could not be completed.' })
        notifyServer(notice, details)
        return
      }

      const notice = readNotification(data.notification) ?? (response.ok ? undefined : rejectionNotice(response.status))
      const current = data.record
      const conflict = response.status === 409 && row && current?.id === row.id && current.values
        ? { before: row, current } : undefined
      const result = await refreshList(router, props, () => listeners.size > 0)
      if (!listeners.size || result.status === 'cancelled' && !ownsPage()) {
        if (response.ok) notifyServer(notice)
        return
      }
      const failed = result.status === 'failed'
      const partial = failed && response.ok
      // An unchanged row action succeeds without a write notification.
      const failedRefresh = row && method === 'POST' && !notice ? refreshError : partialMessage
      const outcome = partial ? feedbackMessage(failedRefresh) : notice
      const message = outcome?.message ?? (partial ? failedRefresh : '')
      update({ error: !response.ok || failed, message: response.ok && !failed ? '' : message, needsRefresh: result.status !== 'loaded', conflict })
      notifyServer(outcome, failed ? result.details : details)
    } catch {
      if (!ownsPage()) return
      const notice = feedbackMessage(unknownDelete)
      update({ error: true, message: notice?.message ?? unknownDelete, needsRefresh: true })
      notifyServer(notice)
    } finally {
      update({ busy: false })
    }
  }

  return {
    getState: () => state,
    subscribe: (listener: () => void) => {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    refresh,
    confirmRemove,
    runAction,
    remove,
    restore,
    restoreSelected,
    confirmTrashSelected,
    updateSelected,
  }
}

// Selection is presentation state, scoped to the latest page of server-authorized rows.
export function rowActionTrigger(control: HTMLElement): HTMLElement {
  const popup = control.closest('.flint-list-popover')
  return popup?.parentElement?.querySelector<HTMLElement>('[popovertarget]') ?? control
}

export function selectableRows(props: Pick<ListProps, 'bulkTrashUrl' | 'bulkRestoreUrl' | 'bulkUpdates' | 'rows'>) {
  return (props.rows ?? []).filter(row => row.revision && (
    props.bulkTrashUrl && row.deleteUrl || props.bulkRestoreUrl && row.restoreUrl || props.bulkUpdates?.length && row.editUrl
  ))
}

const amounts = new Map<string, Intl.NumberFormat>()

// Keep integer minor units exact even above Number.MAX_SAFE_INTEGER.
function money(value: string, currency: string, language: Language) {
  const key = language + currency
  const format = amounts.get(key) ?? new Intl.NumberFormat(language, { style: 'currency', currency })
  amounts.set(key, format)
  const digits = format.resolvedOptions().maximumFractionDigits ?? 2
  const units = BigInt(value)
  const scale = 10n ** BigInt(digits)
  const whole = units / scale
  const fraction = ((units < 0n ? -units : units) % scale).toString().padStart(digits, '0')
  return format.formatToParts(units < 0n && whole === 0n ? -0 : whole)
    .map(part => part.type === 'fraction' ? fraction : part.value).join('')
}

export function display(value: EditorValue | undefined, language: Language = 'en', currency?: string) {
  if (value === null || value === undefined || value === '') return '—'
  if (Array.isArray(value)) return value.length ? value.join(', ') : '—'
  if (typeof value === 'boolean') return translate(language, value ? 'Yes' : 'No')
  if (currency && /^[A-Z]{3}$/.test(currency) && /^-?\d+$/.test(String(value))) return money(String(value), currency, language)
  return String(value)
}

export function entryValue(kind: string, input: HTMLInputElement | HTMLTextAreaElement): FieldValue {
  if (kind === 'boolean' && input instanceof HTMLInputElement) return input.checked
  if (kind === 'integer') {
    return input.value === '' ? null : input.value
  }
  return input.value
}

// Partition the row's available actions; placement never creates a capability.
export function rowActionGroups(
  resource: ListProps['resource'], row: ListRecord, canView: boolean,
): { overflow: boolean; actions: RowAction[] }[] {
  const placements = resource.overflowActions ?? (resource.compactActions ? ['delete'] : [])
  const available = [
    canView && 'view', row.editUrl && 'edit', row.restoreUrl && 'restore', row.deleteUrl && 'delete',
  ].filter((action): action is RowAction => Boolean(action))
  return [false, true].map(overflow => ({
    overflow,
    actions: available.filter(action => placements.includes(action) === overflow),
  })).filter(group => group.actions.length > 0 || group.overflow && !!row.rowActions?.length)
}
