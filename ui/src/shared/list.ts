import type { Router } from '@inertiajs/core'

import type { DiagnosticDetails, FailureDetails, FieldValue, ListProps, ListRecord, RecordData, Resource } from './contracts.ts'
import { confirmAction, notify } from './feedback.ts'
import { currentLocale, translate, type Language } from './locale.ts'
import { requestJSON } from './request.ts'

export function resourceFilters(resource: Resource) {
  return resource.filters ?? resource.fields.filter(field => field.filter)
}

export function filterValues(form: HTMLFormElement) {
  const filters: Record<string, string> = {}
  new FormData(form).forEach((value, key) => {
    if (typeof value === 'string' && value !== '') filters[key] = value
  })
  return filters
}

export function pageURL(props: Pick<ListProps, 'resource' | 'filters'>, page: number) {
  const params = new URLSearchParams({ page: String(page) })
  for (const [key, value] of Object.entries(props.filters ?? {})) {
    params.set(`filter.${key}`, value)
  }
  return `${props.resource.url}?${params}`
}

type ListRouter = Pick<Router, 'get' | 'reload'>
type RefreshResult = { status: 'loaded' | 'failed' | 'cancelled', details?: FailureDetails }

function refreshList(router: ListRouter, props: ListProps) {
  return new Promise<RefreshResult>(resolve => {
    let result: RefreshResult = { status: 'failed' }
    let correctingPage = false

    const handlers: NonNullable<Parameters<Router['reload']>[0]> = {
      onCancel: () => { result = { status: 'cancelled' } },
      onNetworkError: () => false,
      onHttpException: response => {
        // An explicit table reload keeps the last readable page in place on failure.
        const page = response.data as { props?: { error?: FailureDetails }, flash?: { flintDiagnostic?: DiagnosticDetails } } | null
        const error = page?.props?.error
        result = {
          status: 'failed',
          details: { requestId: error?.requestId ?? response.headers['x-request-id'], diagnostic: page?.flash?.flintDiagnostic },
        }
        return false
      },
    }
    router.reload({
      ...handlers,
      showProgress: true,
      onSuccess: ({ props: fresh }) => {
        if (typeof fresh.page !== 'number' || typeof fresh.total !== 'number' ||
            typeof fresh.pageSize !== 'number' || fresh.pageSize <= 0) return
        const lastPage = Math.max(1, Math.ceil(fresh.total / fresh.pageSize))
        if (fresh.page <= lastPage) {
          result = { status: 'loaded' }
          return
        }

        correctingPage = true
        router.get(pageURL(props, lastPage), {}, {
          ...handlers,
          replace: true,
          preserveScroll: true,
          preserveState: true,
          onSuccess: ({ props: corrected }) => {
            if (corrected.page === lastPage) result = { status: 'loaded' }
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
    title: name ? translate(language, 'Delete “{name}”?', { name }) : translate(language, 'Delete this record?'),
    confirmLabel: translate(language, 'Delete'),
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
    const result = await refreshList(router, props)
    update({ busy: false, needsRefresh: result.status !== 'loaded' && state.needsRefresh })
    if (result.status === 'loaded') {
      announce('info', 'Data refreshed.')
    } else if (result.status === 'failed') {
      update({ error: true, message: refreshError })
      announce('error', refreshError, result.details)
    }
  }

  function announce(type: 'info' | 'success' | 'warning' | 'error', message: string, details?: FailureDetails) {
    notify({ type, message: translate(currentLocale.getState().language, message), ...details })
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

  async function remove(props: ListProps, row: ListRecord) {
    if (!row.deleteUrl || state.busy || state.needsRefresh) return

    const source = window.location.href
    update({ busy: true, error: false, message: '', conflict: undefined })
    try {
      const { response, data } = await requestJSON<{ location: string, record: RecordData }>(row.deleteUrl, 'DELETE', { revision: row.revision })
      const details = { diagnostic: data.diagnostic, requestId: data.requestId }
      if (response.ok && data.location !== props.resource.url || response.status >= 500) {
        update({ error: true, message: unknownDelete, needsRefresh: true })
        announce('error', unknownDelete, details)
        return
      }
      if (!response.ok && response.status !== 403 && response.status !== 404 && response.status !== 409) {
        const message = response.status === 419
          ? 'Your session expired. Sign in again before retrying.'
          : response.status === 401 ? 'Sign in to continue.' : 'The operation could not be completed.'
        update({ error: true, message })
        announce('error', message, details)
        return
      }
      if (window.location.href !== source || listeners.size === 0) {
        if (response.ok) announce('success', 'Record deleted.')
        return
      }

      const message = response.ok ? 'Record deleted.'
        : response.status === 409 ? 'The record changed. Review it before deleting.'
          : response.status === 403 ? 'Access denied.' : 'The record is no longer available.'
      const current = data.record
      const conflict = response.status === 409 && current?.id === row.id && current.values
        ? { before: row, current } : undefined
      const result = await refreshList(router, props)
      const failed = result.status === 'failed'
      const outcome = failed && response.ok ? 'Record deleted. Could not refresh the list.' : message
      update({ error: !response.ok || failed, message: response.ok && !failed ? '' : outcome, needsRefresh: result.status !== 'loaded', conflict })
      announce(response.ok ? failed ? 'warning' : 'success' : response.status === 409 ? 'warning' : 'error', outcome,
        failed ? result.details : details)
    } catch {
      update({ error: true, message: unknownDelete, needsRefresh: true })
      announce('error', unknownDelete)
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
