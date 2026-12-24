import type { Router } from '@inertiajs/core'
import type { GridSort } from '../datagrid/contract.ts'

import type { ActionEffect, BulkUpdateAction, DiagnosticDetails, EditorValue, FailureDetails, FieldChoice, FieldValue, Filter, ListProps, ListRecord, RecordData, Resource, RowAction } from './contracts.ts'
import { confirmAction, notifyServer, readNotification, type Notification } from './feedback.ts'
import { csrfToken } from './csrf.ts'
import type { IconName } from './icons.ts'
import { currentLocale, feedbackMessage, localized, translate, type Language } from './locale.ts'
import {
  actionCatalog, actionError, actionPayload, applyActionEffect, changeActionValue, confirmWithHost, fieldBadge, invalidActionDraft, newActionDraft,
  recordActionControls, reviewActionDraft, type ActionControl, type ActionDraft, type ActionValidation,
} from './recordActions.ts'
import { batchCounts } from './gridControls.ts'
import { viewedRecord } from './recordDetail.ts'
import { rejectionNotice, requestJSON } from './request.ts'
import { visitStarted } from './visit.ts'
import { formatRange, formatRangeChip, isRangeFilterKind, localInputToRFC3339 } from './temporal.ts'

// The server supplies the export URL with the next list. Keep the previous
// selection unavailable during navigation, including interrupted visits.
export function watchListNavigation(router: Pick<Router, 'on'>, setPending: (pending: boolean) => void) {
  const visits = new Set<string>()
  const start = router.on('start', ({ detail: { visit } }) => {
    if (visit.async || visit.prefetch) return
    visits.add(visit.id)
    setPending(true)
  })
  const finish = router.on('finish', ({ detail: { visit } }) => {
    if (visits.delete(visit.id) && !visits.size) setPending(false)
  })
  return () => { start(); finish() }
}

// The CSRF token can rotate while a list remains mounted. Let the browser
// handle the resulting file download without buffering it in the client.
export function prepareExport(form: HTMLFormElement) {
  const token = form.elements.namedItem('_token')
  if (token instanceof HTMLInputElement) token.value = csrfToken()
  form.hidePopover()
}

export function resourceFilters(resource: Resource) {
  return resource.filters ?? resource.fields.filter(field => field.filter)
}

export type ListFilter = Filter & { choices?: FieldChoice[] }

export function listFilters({ resource, filters }: Pick<ListProps, 'resource' | 'filters'>, language: Language): ListFilter[] {
  return resourceFilters(resource).filter(filter => filter.kind !== 'search').map(filter => {
    if (filter.kind === 'boolean') {
      // Keep direct or saved URLs like enabled=1 selected on a second submit.
      const current = filters?.[filter.key]
      const selected = booleanFilterKey(current)
      const field = resource.fields.find(f => f.key === filter.key && f.kind === 'boolean' && f.read && !f.hideOnIndex)
      const choices = ['true', 'false'].map(key => {
        const badge = field && fieldBadge(field, key, language)
        return {
          value: current && selected === key ? current : key,
          label: badge?.label ?? translate(language, key === 'true' ? 'Yes' : 'No'),
        }
      })
      return { ...filter, choices }
    }
    if ('choices' in filter && filter.choices?.length) {
      const choices = filter.choices.map(choice => ({
        ...choice,
        label: localized(language, choice.label, choice.labels),
      }))
      const rawCurrent = filters?.[filter.key]
      const current = resource.softDelete && filter.key === 'deleted' ? trashMode(rawCurrent) : rawCurrent
      if (filter.kind === 'multiselect') {
        for (const item of parseMultiFilter(current)) {
          if (!choices.some(choice => choice.value === item)) choices.push({ value: item, label: item })
        }
      } else if (current && !choices.some(choice => choice.value === current)) {
        choices.push({ value: current, label: current })
      }
      return { ...filter, choices }
    }
    if (filter.kind !== 'text') return filter
    const badges = resource.fields.find(field => field.key === filter.key)?.badges
    if (!badges) return filter
    const choices = Object.entries(badges).filter(([value]) => value !== '').map(([value, badge]) => ({
      value, label: localized(language, badge.label, badge.labels),
    }))
    if (!choices.length) return filter
    // Saved filters can outlive a status in the current badge palette.
    const current = filters?.[filter.key]
    if (current && !Object.hasOwn(badges, current)) choices.push({ value: current, label: current })
    return { ...filter, choices }
  })
}

export function resourceSearch(resource: Resource) {
  return resource.filters?.find(field => field.kind === 'search')
}

// Match strconv.ParseBool without treating absent or invalid values as false.
function booleanFilterKey(value?: string) {
  switch (value) {
    case 'true': case '1': case 't': case 'T': case 'True': case 'TRUE': return 'true'
    case 'false': case '0': case 'f': case 'F': case 'False': case 'FALSE': return 'false'
  }
}

export function toggleChecked(value?: string, defaultChecked = false) {
  return value ? booleanFilterKey(value) === 'true' : defaultChecked
}

export function trashMode(value?: string): '' | 'with' | 'only' {
  const normalized = value?.trim().toLowerCase()
  if (!normalized || normalized === 'without') return ''
  if (normalized === 'with') return 'with'
  if (normalized === 'only' || booleanFilterKey(value) === 'true') return 'only'
  return ''
}

interface EmptyList {
  label: string
  hint?: string
  icon?: IconName
}

function filterLabelValue(filter: ListFilter, raw: string, language: Language) {
  if (raw === '') return translate(language, 'Empty string')
  if (filter.kind === 'toggle') return toggleChecked(raw) ? '' : translate(language, 'No')
  if (filter.kind === 'multiselect') {
    return parseMultiFilter(raw).map(item => {
      const match = filter.choices?.find(choice => choice.value === item)
      return match ? localized(language, match.label, match.labels) : item
    }).join(', ')
  }
  const choice = filter.choices?.find(item => item.value === raw)
  if (choice) return localized(language, choice.label, choice.labels)
  if (isRangeFilterKind(filter.kind)) return formatRangeChip(raw)
  switch (filter.kind) {
    case 'boolean':
    case 'text':
    case 'integer':
    case 'date':
    case 'datetime':
    case 'decimal':
    case 'float':
    case 'select':
      return raw
    default:
      return ''
  }
}

// Only an exact local Filterable field can match an empty string.
function matchesEmpty(resource: Resource, key: string) {
  return !key.includes('.') && resource.fields.some(field => field.filter && field.key === key)
}

// Use the query returned with the page, never drafts in the toolbar. Trash
// counts towards Reset filters, but has its own message when used alone.
export function listResult(props: ListProps, language: Language, pending: boolean, failed: boolean, view?: string) {
  const { resource, filters = {} } = props
  const searchField = resourceSearch(resource)
  const searchValue = searchField ? filters[searchField.key] ?? '' : ''
  const deletedMode = resource.softDelete ? trashMode(filters.deleted) : ''
  const trash = deletedMode !== ''
  const onlyTrash = deletedMode === 'only'
  const applied = new Set(Object.keys(filters).filter(key => {
    if (key === searchField?.key) return false
    if (resource.softDelete && key === 'deleted') return trash
    return filters[key] !== '' || matchesEmpty(resource, key)
  }))
  const extra = applied.size - Number(trash)
  const filterFields = listFilters(props, language)
  // Display only public filter descriptors, in the order the host declared.
  const activeFilters = filterFields.filter(field => applied.has(field.key)).map(field => {
    if (resource.softDelete && field.key === 'deleted' && field.kind !== 'toggle') {
      const chip = deletedMode === 'only' ? 'Deleted only' : 'With deleted'
      return { key: field.key, label: translate(language, chip), value: '' }
    }
    return {
      key: field.key, label: localized(language, field.label, field.labels),
      value: filterLabelValue(field, filters[field.key], language),
    }
  })
  const rows = props.gridScroll?.data ?? props.rows ?? []
  const t = (key: string) => translate(language, key)
  function emptyState(): EmptyList {
    if (rows.length || failed) return { label: '' }
    if (pending) return { label: t('Loading records…') }
    // Cursor pages have page=1 and an unknown total. Only the server knows
    // the recovery URL for the current pagination strategy.
    if (props.gridPager?.refresh) return { label: t('No records on this page.'), icon: 'document' }
    // A custom search scope can match literal spaces. The server omits ignored terms.
    if (searchValue) {
      return extra
        ? { label: t('No records match this search and these filters.'), hint: t('Try changing your search or filters.'), icon: 'search' }
        : { label: t('No results for this search.'), hint: t('Try changing or clearing your search.'), icon: 'search' }
    }
    if (extra) return { label: t('No records match these filters.'), hint: t('Try changing or resetting the filters.'), icon: 'filters' }
    if (onlyTrash) return { label: t('Trash is empty.'), hint: t('Reset filters to leave the trash.'), icon: 'trash' }
    const custom = resource.presentation?.grid?.emptyState
    const label = custom?.translations?.[language]?.trim() || custom?.text.trim() || t('No records available yet.')
    return { label, icon: 'folder' }
  }
  const filterLinks = listFilterLinks(props, language, view)
  // One selected shortcut already has a visible reset (All). Keep the strip
  // for combinations, unknown values and explicit empty matches.
  const shortcutOnly = applied.size === 1 && filterLinks?.items.some(item => item.active && item.value !== '')
  return {
    rows, searchField, searchValue, filterFields, filterLinks, activeFilters,
    filterCount: applied.size, showFilterStrip: applied.size > 0 && !shortcutOnly, empty: emptyState(),
  }
}

export function listFilterLinks(props: ListProps, language: Language, view?: string) {
  const config = props.resource.presentation?.grid?.filterLinks
  if (!config) return
  const { key, values, labels } = config
  const field = props.resource.fields.find(item => item.key === key && item.read && !item.hideOnIndex)
  if (!field?.badges || (field.kind !== 'text' && field.kind !== 'boolean')) return
  const filter = resourceFilters(props.resource).find(item => item.key === key && item.kind === field.kind)
  if (!filter) return
  const current = props.filters?.[key]
  const selected = filter.kind === 'boolean' ? booleanFilterKey(current) : current
  const items = values.flatMap(value => {
    const badge = fieldBadge(field, value, language)
    if (!value || !badge) return []
    return [{
      value, label: localized(language, badge.label, labels?.[value]),
      url: pageURL({ ...props, filters: { ...props.filters, [key]: value } }, view),
      active: selected === value,
    }]
  })
  if (!items.length) return
  // An explicit empty value is a real filter. All removes the key entirely.
  items.unshift({ value: '', label: translate(language, 'All'), url: withoutListFilter(props, key, view), active: current === undefined })
  return { label: localized(language, filter.label, filter.labels), items }
}

export function withoutListFilter(props: ListProps, key: string, view?: string) {
  const filters = { ...props.filters }
  delete filters[key]
  return pageURL({ ...props, filters }, view)
}

// Reset must keep the exact applied search, even when a saved URL contains spaces.
export function appliedSearchFilters({ resource, filters }: ListProps): Record<string, string> {
  const key = resourceSearch(resource)?.key
  const value = key && filters?.[key]
  return key && value ? { [key]: value } : {}
}

export { preventRepeatedEnter } from './navigation.ts'

export function listSearchFilters(filters: Record<string, string>, key: string, value: string) {
  const next = { ...filters }
  const term = value.trim()
  if (term) next[key] = term
  else delete next[key]
  return next
}

export function parseMultiFilter(raw?: string): string[] {
  if (!raw) return []
  const seen = new Set<string>()
  const out: string[] = []
  for (const part of raw.split(',')) {
    const trimmed = part.trim()
    if (!trimmed || seen.has(trimmed)) continue
    seen.add(trimmed)
    out.push(trimmed)
  }
  return out
}

export function listFilterURL(props: ListLocation, form: FormData, view?: string) {
  const filters: Record<string, string> = {}
  for (const filter of resourceFilters(props.resource)) {
    const { key, kind } = filter
    const previous = props.filters?.[key]
    if (isRangeFilterKind(kind)) {
      const from = form.get('filter.' + key + '.from')
      const to = form.get('filter.' + key + '.to')
      const range = typeof from === 'string' || typeof to === 'string'
        ? formatRange(typeof from === 'string' ? from : '', typeof to === 'string' ? to : '')
        : String(form.get('filter.' + key) ?? '').trim()
      if (range !== '') filters[key] = range
      continue
    }
    if (kind === 'multiselect') {
      const items = form.getAll('filter.' + key)
        .flatMap(entry => typeof entry === 'string' ? parseMultiFilter(entry) : [])
      const unique = [...new Set(items)]
      if (unique.length) filters[key] = unique.join(',')
      continue
    }
    const value = form.get('filter.' + key)
    if (kind === 'toggle') {
      // Unchecked alone cannot distinguish false from an absent condition.
      // Keep an explicit false until its chip is removed or filters are reset.
      if (value === 'true') filters[key] = previous && toggleChecked(previous) ? previous : 'true'
      else if ('defaultChecked' in filter && filter.defaultChecked) filters[key] = 'false'
      else if (previous && !toggleChecked(previous) && !(props.resource.softDelete && key === 'deleted')) filters[key] = previous
    } else if (typeof value === 'string' && (value !== '' || (previous === '' && matchesEmpty(props.resource, key)))) {
      filters[key] = value
    }
  }
  return pageURL({ ...props, filters }, view)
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

type ListRouter = Pick<Router, 'get' | 'reload'> & Partial<Pick<Router, 'visit'>>
type RefreshResult = { status: 'loaded' | 'failed' | 'cancelled', page?: ListProps, notification?: Notification, details?: FailureDetails }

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
    const started = visitStarted(onStart => router.reload({
      ...handlers,
      onStart,
      showProgress: true,
      reset: props.gridScroll ? ['gridScroll'] : [],
      onSuccess: ({ props: fresh, flash }) => {
        if (!accepted || !isActive()) {
          result = { status: 'cancelled' }
          return
        }
        const record = fresh.record as ListRecord | undefined
        if (record && typeof record === 'object' && typeof record.id === 'string' && typeof fresh.page !== 'number') {
          const singlePage = { ...fresh, rows: [record], page: 1, pageSize: 1, total: 1 } as unknown as ListProps
          result = {
            status: 'loaded',
            page: singlePage,
            notification: readNotification(flash?.notification ?? fresh.refreshNotification),
          }
          return
        }
        if (typeof fresh.page !== 'number' || typeof fresh.total !== 'number' ||
            typeof fresh.pageSize !== 'number' || fresh.pageSize <= 0) return
        const refresh = (fresh.gridPager as ListProps['gridPager'])?.refresh
        if (!refresh) {
          result = { status: 'loaded', page: fresh as unknown as ListProps, notification: readNotification(flash?.notification ?? fresh.refreshNotification) }
          return
        }

        correctingPage = true
        accepted = false
        const correcting = visitStarted(onStart => router.get(refresh, {}, {
          ...handlers,
          onStart,
          replace: true,
          preserveScroll: true,
          preserveState: true,
          onSuccess: ({ props: corrected, flash }) => {
            if (!accepted || !isActive()) result = { status: 'cancelled' }
            else if (!(corrected.gridPager as ListProps['gridPager'])?.refresh) result = { status: 'loaded', page: corrected as unknown as ListProps, notification: readNotification(flash?.notification ?? corrected.refreshNotification) }
          },
          onFinish: () => resolve(result),
        }))
        if (!correcting) resolve(result)
      },
      onFinish: () => {
        if (!correctingPage) resolve(result)
      },
    }))
    if (!started) resolve(result)
  }).catch((): RefreshResult => ({ status: 'failed' }))
}

interface ListState {
  actionForm?: ActionDraft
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

function reviewListAction(draft: ActionDraft, page?: ListProps) {
  if (!page) return
  const { action, row, records } = draft.control
  const catalog = actionCatalog(page).filter(entry => entry.key === action.key)
  const target = row ? viewedRecord(page, row.id) : records.map(({ id }) =>
    viewedRecord(page, id) ?? { id, values: {} })
  if (!target) return
  const [control] = recordActionControls(catalog, target, currentLocale.getState().language)
  return reviewActionDraft(draft, control)
}

export interface ListActionsOptions {
  onDeleted?: (location: string) => void
}

export function createListActions(router: ListRouter, options?: ListActionsOptions) {
  const listeners = new Set<() => void>()
  let state: ListState = { busy: false, error: false, message: '', needsRefresh: false }
  let confirming = false
  let awaitingReview: ActionDraft | undefined

  function update(patch: Partial<ListState>) {
    state = { ...state, ...patch }
    for (const listener of listeners) listener()
  }

  async function refresh(props: ListProps, explicit = true) {
    if (state.busy) return
    update({ busy: true, error: false, message: '', conflict: undefined })
    const source = window.location.href
    const result = await refreshList(router, props, () => listeners.size > 0, explicit)
    update({ busy: false, needsRefresh: result.status !== 'loaded' && state.needsRefresh })
    if (!listeners.size || result.status === 'failed' && window.location.href !== source) return
    if (result.status === 'loaded') {
      if (awaitingReview) {
        update({ actionForm: reviewListAction(awaitingReview, result.page) })
        awaitingReview = undefined
      }
      notifyServer(result.notification)
    } else if (result.status === 'failed') {
      const notice = result.notification ?? feedbackMessage(refreshError)
      update({ error: true, message: result.notification?.message ?? refreshError })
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

  function trashPayload(row: ListRecord) {
    return row.snapshot ? { snapshot: row.snapshot } : { revision: row.revision }
  }

  function batchTrashRecords(props: ListProps, rows: ListRecord[], check: (row: ListRecord) => string | undefined) {
    return rows
      .filter(row => Boolean(check(row)) && (!props.resource.versioned || Boolean(row.revision)))
      .map(({ id, revision, snapshot }) => ({ id, revision: revision ?? snapshot ?? '' }))
  }

  function remove(props: ListProps, row: ListRecord) {
    const partialMessage = props.resource.softDelete ? 'Record moved to trash. Could not refresh the list.' : 'Record deleted. Could not refresh the list.'
    return mutate(props, row.deleteUrl, 'DELETE', trashPayload(row), partialMessage, row)
  }

  function restore(props: ListProps, row: ListRecord) {
    return mutate(props, row.restoreUrl, 'PATCH', trashPayload(row), 'Record restored. Could not refresh the list.', row)
  }

  async function confirmForceDelete(props: ListProps, row: ListRecord, trigger?: HTMLElement) {
    if (confirming || !row.forceDeleteUrl || state.busy || state.needsRefresh) return
    confirming = true
    const source = window.location.href
    const { language } = currentLocale.getState()
    try {
      const confirmed = await confirmAction({
        title: translate(language, 'Delete permanently?'),
        message: translate(language, 'This record will be permanently removed and cannot be restored.'),
        confirmLabel: translate(language, 'Delete permanently'),
        cancelLabel: translate(language, 'Cancel'),
        danger: true,
        trigger,
      })
      if (confirmed && window.location.href === source && listeners.size > 0) {
        await mutate(props, row.forceDeleteUrl, 'DELETE', trashPayload(row),
          'Record permanently deleted. Could not refresh the list.', row)
      }
    } finally {
      confirming = false
    }
  }

  async function confirmForceDeleteSelected(props: ListProps, rows: ListRecord[], trigger?: HTMLElement) {
    const records = batchTrashRecords(props, rows, row => row.forceDeleteUrl)
    if (!records.length || !props.bulkForceDeleteUrl || confirming || state.busy || state.needsRefresh) return
    confirming = true
    const source = window.location.href
    const { language } = currentLocale.getState()
    try {
      const confirmed = await confirmAction({
        title: translate(language, 'Delete selected permanently?'),
        message: batchCounts(records.length, rows.length),
        confirmLabel: translate(language, 'Delete permanently'),
        cancelLabel: translate(language, 'Cancel'),
        danger: true,
        trigger,
      })
      if (confirmed && window.location.href === source && listeners.size > 0) {
        await mutate(props, props.bulkForceDeleteUrl, 'POST', { records },
          'Selected records permanently deleted. Could not refresh the list.')
      }
    } finally {
      confirming = false
    }
  }

  function runAction(props: ListProps, row: ListRecord, action: BulkUpdateAction) {
    if (!row.revision || !row.rowActions?.some(item => item.url === action.url)) return
    return mutate(props, action.url, 'POST', { revision: row.revision }, 'Record updated. Could not refresh the list.', row)
  }

  async function beginAction(props: ListProps, control: ActionControl, trigger?: HTMLElement) {
    if (confirming || state.actionForm || state.busy || state.needsRefresh || !control.records.length || control.disabled) return
    const approval = confirmWithHost(control, currentLocale.getState().language, trigger)
    if (!approval && (control.action.form || control.confirm)) {
      update({ actionForm: newActionDraft(control, trigger), message: '', conflict: undefined })
      return
    }
    const source = window.location.href
    confirming = true
    try {
      if (approval && !await approval) return
      if (listeners.size && window.location.href === source) await executeAction(props, control)
    } finally {
      confirming = false
    }
  }

  function changeActionField(key: string, value: EditorValue) {
    const draft = state.actionForm
    if (!draft || state.busy) return
    update({ actionForm: changeActionValue(draft, key, value) })
  }

  function cancelAction() {
    if (!state.busy) update({ actionForm: undefined })
  }

  function submitAction(props: ListProps) {
    const draft = state.actionForm
    if (draft?.control.records.length && !draft.control.disabled) return executeAction(props, draft.control, draft)
  }

  function executeAction(props: ListProps, control: ActionControl, draft?: ActionDraft) {
    return mutate(props, control.url, 'POST', actionPayload(control, draft), control.row
      ? 'Record updated. Could not refresh the list.' : 'Selected records updated. Could not refresh the list.', control.row, draft)
  }

  async function confirmTrashSelected(props: ListProps, rows: ListRecord[], trigger?: HTMLElement) {
    const records = batchTrashRecords(props, rows, row => row.deleteUrl)
    if (!records.length || !props.bulkTrashUrl || confirming || state.busy || state.needsRefresh) return
    confirming = true
    const source = window.location.href
    const { language } = currentLocale.getState()
    try {
      const confirmed = await confirmAction({
        title: translate(language, 'Move selected records to trash?'),
        message: batchCounts(records.length, rows.length),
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
    const records = batchTrashRecords(props, rows, row => row.restoreUrl)
    if (!records.length) return
    return mutate(props, props.bulkRestoreUrl, 'POST', { records },
      'Records restored. Could not refresh the list.')
  }

  function updateSelected(props: ListProps, action: BulkUpdateAction, rows: ListRecord[]) {
    if (!rows.length) return
    return mutate(props, action.url, 'POST', { records: rows.map(({ id, revision }) => ({ id, revision })) },
      'Selected records updated. Could not refresh the list.')
  }

  async function mutate(props: ListProps, url: string | undefined, method: 'DELETE' | 'PATCH' | 'POST', body: unknown, partialMessage: string, row?: ListRecord, draft?: ActionDraft) {
    if (!url || state.busy || state.needsRefresh) return

    const source = window.location.href
    const ownsPage = () => window.location.href === source && listeners.size > 0
    let nextForm: ActionDraft | undefined
    update({ busy: true, error: false, message: '', conflict: undefined })
    try {
      const { response, data } = await requestJSON<ActionValidation & { location: string, record: RecordData, message?: string, effect?: ActionEffect }>(url, method, body)
      const details = { diagnostic: ownsPage() ? data.diagnostic : undefined, requestId: data.requestId }
      if (!ownsPage()) {
        if (response.ok && (data.effect || data.location === props.resource.url)) notifyServer(data.notification)
        return
      }
      if (response.ok && data.effect) {
        const baseNotice = readNotification(data.notification)
        const notice = baseNotice
          ? { ...baseNotice, ...(data.effect.operationId && { operationId: data.effect.operationId }) }
          : undefined
        if (notice) notifyServer(notice, details)
        const outcome = applyActionEffect(data.effect, !!notice, target => {
          if (router.visit) router.visit(target)
          else router.get(target)
        })
        if (outcome.redirected) return
        const result = await refreshList(router, props, () => listeners.size > 0)
        if (!listeners.size || result.status === 'cancelled' && !ownsPage()) return
        update({ error: result.status === 'failed', message: result.status === 'failed' ? refreshError : '', needsRefresh: result.status !== 'loaded' })
        return
      }
      if (response.ok && method === 'DELETE' && options?.onDeleted) {
        notifyServer(readNotification(data.notification), details)
        options.onDeleted(data.location === props.resource.url ? data.location : props.resource.url)
        return
      }
      if (response.ok && data.location !== props.resource.url || response.status >= 500) {
        const notice = feedbackMessage(unknownDelete)
        update({ error: true, message: unknownDelete, needsRefresh: true })
        notifyServer(notice, details)
        return
      }
      if (!response.ok && response.status !== 403 && response.status !== 404 && response.status !== 409) {
        let notice = readNotification(data.notification) ?? rejectionNotice(response.status)
        if (response.status === 422) {
          const summary = actionError(data, currentLocale.getState().language, draft)
          if (draft) {
            nextForm = invalidActionDraft(draft, data, summary || data.message || notice?.message || '')
            return
          }
          if (summary) notice = { ...notice, type: 'error', message: summary }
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
      if (response.status === 409 && draft) {
        if (result.status === 'loaded') nextForm = reviewListAction(draft, result.page)
        else awaitingReview = draft
      }
      const failed = result.status === 'failed'
      const partial = failed && response.ok
      // An unchanged row action succeeds without a write notification.
      const failedRefresh = row && method === 'POST' && !notice ? refreshError : partialMessage
      const outcome = partial ? feedbackMessage(failedRefresh) : notice
      const message = partial ? failedRefresh : notice?.message ?? ''
      update({ error: !response.ok || failed, message: response.ok && !failed ? '' : message, needsRefresh: result.status !== 'loaded', conflict })
      notifyServer(outcome, failed ? result.details : details)
    } catch {
      if (!ownsPage()) return
      const notice = feedbackMessage(unknownDelete)
      update({ error: true, message: unknownDelete, needsRefresh: true })
      notifyServer(notice)
    } finally {
      update({ busy: false, ...(draft && { actionForm: nextForm }) })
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
    confirmForceDelete,
    confirmForceDeleteSelected,
    runAction,
    beginAction,
    changeActionField,
    cancelAction,
    submitAction,
    remove,
    restore,
    restoreSelected,
    confirmTrashSelected,
    updateSelected,
  }
}

export { rowActionTrigger } from './disclosure.ts'

// Selection is presentation state, scoped to the latest page of server-authorized rows.
export function selectableRows(props: Pick<ListProps, 'bulkTrashUrl' | 'bulkRestoreUrl' | 'bulkForceDeleteUrl' | 'bulkUpdates' | 'recordActions' | 'batchEdit' | 'rows'> & { resource?: Pick<Resource, 'versioned'> }) {
  const versioned = props.resource?.versioned
  return (props.rows ?? []).filter(row => {
    const canTrashRow = versioned === false || Boolean(row.revision || row.snapshot)
    if (canTrashRow && (props.bulkTrashUrl && row.deleteUrl || props.bulkRestoreUrl && row.restoreUrl ||
        props.bulkForceDeleteUrl && row.forceDeleteUrl)) return true
    return Boolean(row.revision) && (
      props.bulkUpdates?.length && row.editUrl ||
      props.recordActions?.some(action => action.bulkUrl && row.recordActions?.some(item => item.key === action.key && item.url)) ||
      !!props.batchEdit?.rows?.[row.id]
    )
  })
}

export { display } from './gridValue.ts'

export function currencyInputHint(currency: string | undefined, language: Language) {
  if (!currency) return
  return currency === 'RUB' ? translate(language, 'Enter the amount in kopecks.')
    : translate(language, 'Enter the amount in minor units of {currency}.', { currency })
}

export function entryValue(kind: string, input: HTMLInputElement | HTMLTextAreaElement): FieldValue {
  if (kind === 'boolean' && input instanceof HTMLInputElement) return input.checked
  if (kind === 'datetime') return localInputToRFC3339(input.value)
  if (kind === 'integer' || kind === 'decimal' || kind === 'float' || kind === 'date') {
    return input.value === '' ? null : input.value
  }
  return input.value
}

// Partition the row's available actions; placement never creates a capability.
export function rowActionGroups(
  resource: ListProps['resource'], row: ListRecord, canView: boolean, commands: ActionControl[] = [],
) {
  const placements = resource.overflowActions ?? (resource.compactActions ? ['delete'] : [])
  const available = [
    canView && 'view', row.editUrl && 'edit', row.restoreUrl && 'restore', row.deleteUrl && 'delete',
    row.forceDeleteUrl && 'forceDelete',
  ].filter((action): action is RowAction => Boolean(action))
  return [false, true].map(overflow => ({
    overflow,
    actions: available.filter(action => placements.includes(action) === overflow),
    commands: commands.filter(control => !control.action.primary === overflow),
  })).filter(group => group.actions.length || group.commands.length || group.overflow && row.rowActions?.length)
}
