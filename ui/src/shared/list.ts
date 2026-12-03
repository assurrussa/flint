import type { Router } from '@inertiajs/core'

import type { FieldValue, ListProps, ListRecord, Resource } from './contracts.ts'
import { translate, type Language } from './locale.ts'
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

function refreshList(router: ListRouter, props: ListProps) {
  return new Promise<boolean>(resolve => {
    let loaded = false
    let correctingPage = false
    router.reload({
      onSuccess: ({ props: fresh }) => {
        if (typeof fresh.page !== 'number' || typeof fresh.total !== 'number' ||
            typeof fresh.pageSize !== 'number' || fresh.pageSize <= 0) return
        const lastPage = Math.max(1, Math.ceil(fresh.total / fresh.pageSize))
        if (fresh.page <= lastPage) {
          loaded = true
          return
        }

        correctingPage = true
        router.get(pageURL(props, lastPage), {}, {
          replace: true,
          preserveScroll: true,
          preserveState: true,
          onSuccess: () => { loaded = true },
          onFinish: () => resolve(loaded),
        })
      },
      onFinish: () => {
        if (!correctingPage) resolve(loaded)
      },
    })
  })
}

interface ListState {
  busy: boolean
  error: boolean
  message: string
  needsRefresh: boolean
}

const refreshError = 'Could not refresh the list.'
const unknownDelete = 'The result could not be confirmed. Check the record before retrying.'

export function createListActions(router: ListRouter) {
  const listeners = new Set<() => void>()
  let state: ListState = { busy: false, error: false, message: '', needsRefresh: false }

  function update(patch: Partial<ListState>) {
    state = { ...state, ...patch }
    for (const listener of listeners) listener()
  }

  async function refresh(props: ListProps) {
    if (state.busy) return
    update({ busy: true, error: false, message: '' })
    const loaded = await refreshList(router, props)
    update({ busy: false, error: !loaded, needsRefresh: !loaded && state.needsRefresh, message: loaded ? '' : refreshError })
  }

  async function remove(props: ListProps, row: ListRecord) {
    if (!row.deleteUrl || state.busy || state.needsRefresh) return

    const source = window.location.href
    update({ busy: true, error: false, message: '' })
    try {
      const { response, data } = await requestJSON<{ location: string }>(row.deleteUrl, 'DELETE', { revision: row.revision })
      if (response.ok && data.location !== props.resource.url || response.status >= 500) {
        throw new Error('Unknown delete result')
      }
      if (!response.ok && response.status !== 403 && response.status !== 404 && response.status !== 409) {
        update({ error: true, message: response.status === 419
          ? 'Your session expired. Sign in again before retrying.'
          : 'The operation could not be completed.' })
        return
      }
      if (window.location.href !== source || listeners.size === 0) return

      const message = response.ok ? 'Record deleted.'
        : response.status === 409 ? 'The record changed. Review it before deleting.'
          : response.status === 403 ? 'Access denied.' : 'The record is no longer available.'
      const loaded = await refreshList(router, props)
      update({ error: !response.ok || !loaded, message: loaded ? message : refreshError, needsRefresh: !loaded })
    } catch {
      update({ error: true, message: unknownDelete, needsRefresh: true })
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
