import type { Router } from '@inertiajs/core'
import type { GridSort, GridVisit } from '../datagrid/contract.ts'

import type { DiagnosticDetails, FailureDetails, FieldValue, ListProps, ListRecord, RecordData, Resource } from './contracts.ts'
import { confirmAction, notifyServer, readNotification, type Notification } from './feedback.ts'
import { currentLocale, feedbackMessage, translate, type Language } from './locale.ts'
import { rejectionNotice, requestJSON } from './request.ts'

export function resourceFilters(resource: Resource) {
  return resource.filters ?? resource.fields.filter(field => field.filter)
}

export function filterValues(form: HTMLFormElement, sort?: GridSort, size?: number) {
  const filters: Record<string, string> = sort ? { sort: sortValue(sort) } : {}
  if (size !== undefined) filters.perPage = String(size)
  new FormData(form).forEach((value, key) => {
    if (typeof value === 'string' && value !== '') filters[key] = value
  })
  return filters
}

function sortValue(sort: GridSort) {
  return sort.direction === 'descending' ? '-' + sort.key : sort.key
}

type ListLocation = Pick<ListProps, 'resource' | 'filters' | 'sort'> & Partial<Pick<ListProps, 'pagination' | 'pageSize'>>

export function selectedPageSize(props: ListLocation) {
  return props.pagination?.sizes?.length ? props.pageSize : undefined
}

export function pageURL(props: ListLocation, request?: number | GridVisit) {
  const visit = typeof request === 'number' ? { page: request } : request
  const params = new URLSearchParams()
  if (visit?.page !== undefined) params.set('page', String(visit.page))
  if (visit?.cursor) params.set('cursor', visit.cursor)
  const size = visit?.size ?? selectedPageSize(props)
  if (size !== undefined && size !== props.pagination?.defaultSize) params.set('perPage', String(size))
  if (props.sort) params.set('sort', sortValue(props.sort))
  for (const [key, value] of Object.entries(props.filters ?? {})) {
    params.set(`filter.${key}`, value)
  }
  return params.size ? `${props.resource.url}?${params}` : props.resource.url
}

type ListRouter = Pick<Router, 'get' | 'reload'>
export function visitGridPage(router: ListRouter, props: ListProps, visit: GridVisit) {
  router.get(pageURL(props, visit), {}, visit.append ? {
    only: ['rows', 'page', 'total', 'gridNavigation', 'pageSize'],
    headers: { 'X-Flint-Append-Grid': '1' },
    preserveState: true,
    preserveScroll: true,
  } : { preserveScroll: true })
}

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
      onSuccess: ({ props: fresh, flash }) => {
        if (!accepted || !isActive()) {
          result = { status: 'cancelled' }
          return
        }
        if (typeof fresh.page !== 'number' || typeof fresh.total !== 'number' ||
            typeof fresh.pageSize !== 'number' || fresh.pageSize <= 0) return
        const restart = Boolean((fresh.gridNavigation as ListProps['gridNavigation'])?.restart)
        const target = fresh.total >= 0
          ? Math.min(100_000, Math.max(1, Math.ceil(fresh.total / fresh.pageSize)))
          : fresh.page > 1 && Array.isArray(fresh.rows) && !fresh.rows.length ? fresh.page - 1 : fresh.page
        if (!restart && fresh.page <= target) {
          result = { status: 'loaded', notification: readNotification(flash?.notification ?? fresh.refreshNotification) }
          return
        }

        correctingPage = true
        accepted = false
        router.get(pageURL(props, restart ? undefined : target), {}, {
          ...handlers,
          replace: true,
          preserveScroll: true,
          preserveState: true,
          onSuccess: ({ props: corrected, flash }) => {
            if (!accepted || !isActive()) result = { status: 'cancelled' }
            else if (corrected.page === (restart ? 1 : target)) result = { status: 'loaded', notification: readNotification(flash?.notification ?? corrected.refreshNotification) }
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
  return resource.fields.filter(({ read, key }) =>
    read && Object.hasOwn(before.values, key) && Object.hasOwn(current.values, key) &&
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
    return mutate(props, row, row.deleteUrl, 'DELETE', partialMessage)
  }

  function restore(props: ListProps, row: ListRecord) {
    return mutate(props, row, row.restoreUrl, 'PATCH', 'Record restored. Could not refresh the list.')
  }

  async function mutate(props: ListProps, row: ListRecord, url: string | undefined, method: 'DELETE' | 'PATCH', partialMessage: string) {
    if (!url || state.busy || state.needsRefresh) return

    const source = window.location.href
    const ownsPage = () => window.location.href === source && listeners.size > 0
    update({ busy: true, error: false, message: '', conflict: undefined })
    try {
      const { response, data } = await requestJSON<{ location: string, record: RecordData }>(url, method, { revision: row.revision })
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
        const notice = readNotification(data.notification) ?? rejectionNotice(response.status)
        update({ error: true, message: notice?.message ?? 'The operation could not be completed.' })
        notifyServer(notice, details)
        return
      }

      const notice = readNotification(data.notification) ?? (response.ok ? undefined : rejectionNotice(response.status))
      const current = data.record
      const conflict = response.status === 409 && current?.id === row.id && current.values
        ? { before: row, current } : undefined
      const result = await refreshList(router, props, () => listeners.size > 0)
      if (!listeners.size || result.status === 'cancelled' && !ownsPage()) {
        if (response.ok) notifyServer(notice)
        return
      }
      const failed = result.status === 'failed'
      const partial = failed && response.ok
      const outcome = partial ? feedbackMessage(partialMessage) : notice
      const message = outcome?.message ?? (partial ? partialMessage : '')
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
    remove,
    restore,
  }
}

export function display(value: FieldValue | undefined, language: Language = 'en') {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'boolean') return translate(language, value ? 'Yes' : 'No')
  return String(value)
}

export function entryValue(kind: string, input: HTMLInputElement | HTMLTextAreaElement): FieldValue {
  if (kind === 'boolean' && input instanceof HTMLInputElement) return input.checked
  if (kind === 'integer') {
    return input.value === '' ? null : input.value
  }
  return input.value
}
