<script setup lang="ts">
import slots from 'virtual:flint-slots'
import { InfiniteScroll, router } from '@inertiajs/vue3'
import { type Component, computed, onMounted, onScopeDispose, toRaw, ref, shallowRef, watch } from 'vue'

import type { BulkUpdateAction, ListProps, ListRecord, RowAction } from '../shared/contracts.ts'
import { feedbackWithin } from '../shared/feedback.ts'
import { createViewReporter } from '../shared/history.ts'
import { actionCatalog, recordActionControls, type ActionControl } from '../shared/recordActions.ts'
import ActionButtons from './ActionButtons.vue'
import ActionDialog from './ActionDialog.vue'
import { exportChecks, exportScope, keepListExport, resumeListExport } from '../shared/listExport.ts'
import ExportControls from './ExportControls.vue'
import ImportDialog from './ImportDialog.vue'
import RecordValue from './RecordValue.vue'
import { appliedSearchFilters, createListActions, display, formQuerySuffix, listFilterURL, listSearchFilters, pageURL, preventRepeatedEnter, recordChanges, listResult, rowActionGroups, rowActionTrigger, selectableRows, toggleChecked, watchListNavigation, withoutListFilter } from '../shared/list.ts'
import { isDialogBackdrop, viewedRecord, loadDetail, resolvedDetail, type DetailResult, recordDetailProps, recordDetailSlot, recordFieldHref, recordMediaSource, recordAttachmentsURL, loadRecordAttachments, loadRecordFileSizes, recordFilePreviewURL, recordFileSize, type RecordAttachments } from '../shared/recordDetail.ts'
import { localized, recordCount } from '../shared/locale.ts'
import { isRangeFilterKind, parseRange } from '../shared/temporal.ts'
import { afterListReset, openResourceForm, recordTitle, restoreListFocus } from '../shared/presentation.ts'
import { rememberRecord } from '../shared/recordNavigation.ts'
import { createGridViews, gridQueryHint, gridScope, resourceListPager } from '../shared/gridViews.ts'
import { columnMinimum, confirmBatch } from '../shared/gridControls.ts'
import GridControls from './GridControls.vue'
import RepeaterPreview from './RepeaterPreview.vue'
import DetailLayout from './DetailLayout.vue'
import InlineEdit from './InlineEdit.vue'
import BatchEditor from './BatchEditor.vue'
import { batchEditRowLabel } from '../shared/batchEditor.ts'
import '../shared/list.css'
import '../shared/activeFilters.css'
import '../shared/presentation.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import ImagePreview from './ImagePreview.vue'
import RowActions from './RowActions.vue'
import Shell from './Shell.vue'
import ShellSlots from './ShellSlots.vue'
import type { GridSort } from '../datagrid/contract.ts'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import Pager from '../datagrid/vue/Pager.vue'
import GridImage from '../datagrid/vue/GridImage.vue'

const props = defineProps<ListProps>()
const exportKey = computed(() => exportScope(props))
const exporter = resumeListExport(router, exportKey.value)
const exportState = shallowRef(exporter.getState())
onScopeDispose(exporter.subscribe(() => { exportState.value = exporter.getState() }))
onScopeDispose(exporter.cancel)
keepListExport(router, exportKey.value, exporter)
watch(exportKey, key => {
  exporter.reset()
  keepListExport(router, key, exporter)
})
onMounted(() => restoreListFocus(toRaw(props.resource)))
const formSuffix = computed(() => formQuerySuffix(props))
const columns = computed(() => props.resource.fields.filter(field => field.read && !field.hideOnIndex))
const readableDetail = computed(() => props.resource.fields.filter(field => field.read && !field.hideOnDetail))
const { locale, t } = useLocale()
const title = computed(() => localized(locale.value.language, props.resource.title, props.resource.titles))
const gridColumns = computed(() => columns.value.map(field => ({ key: field.key,
  label: localized(locale.value.language, field.label, field.labels), minWidth: columnMinimum(field), sortable: field.sortable, image: field.display })))
const fieldsByKey = computed(() => new Map(columns.value.map(field => [field.key, field])))
const grid = createGridViews({ ...props }, url => router.get(url))
const layoutState = shallowRef(grid.getSnapshot())
const pager = computed(() => resourceListPager(props, layoutState.value))
grid.subscribe(() => { layoutState.value = grid.getSnapshot() })
onScopeDispose(grid.dispose)
onMounted(() => grid.sync({ ...props }))
watch(() => ({ ...props }), next => grid.sync(next))
const actions = createListActions(router)
const state = shallowRef(actions.getState())
const navigating = ref(false)
const editingCells = ref(0)
function trackEditor() {
  editingCells.value++
  return () => { editingCells.value-- }
}
const result = computed(() => listResult(props, locale.value.language, state.value.busy || navigating.value, state.value.error))
const searchField = computed(() => result.value.searchField)
const searchValue = computed(() => result.value.searchValue)
const filterFields = computed(() => result.value.filterFields)
const filterCount = computed(() => result.value.filterCount)
const filtersOpen = ref(false)
const moreTools = ref(false)
// A locale or loading-state update must not write applied values over a draft.
const searchDraft = ref(searchValue.value)
watch(searchValue, value => { searchDraft.value = value })
const filterDraft = ref<Record<string, string>>({})
const rangeDraft = ref<Record<string, { from: string, to: string }>>({})
watch(() => JSON.stringify(props.filters), () => {
  filterDraft.value = Object.fromEntries(filterFields.value.map(({ key }) => [key, props.filters?.[key] ?? '']))
  rangeDraft.value = Object.fromEntries(filterFields.value.filter(({ kind }) => isRangeFilterKind(kind))
    .map(({ key }) => [key, parseRange(props.filters?.[key])]))
}, { immediate: true })
const importTrigger = ref<HTMLButtonElement>()
// Retain the original selection across refreshes, including missing rows.
const batchSelection = shallowRef<string[]>()
function closeImport(refresh: boolean) {
  importTrigger.value = undefined
  if (refresh) void actions.refresh(props, false)
}
onScopeDispose(watchListNavigation(router, pending => {
  if (pending) {
    importTrigger.value = undefined
    batchSelection.value = undefined
    exporter.cancel()
  }
  navigating.value = pending
}))
const exportBusy = computed(() => state.value.busy || layoutState.value.busy || navigating.value || exportState.value.busy || !!batchSelection.value)
const changes = computed(() => recordChanges(props.resource, state.value.conflict))
onScopeDispose(actions.subscribe(() => { state.value = actions.getState() }))
const catalog = computed(() => actionCatalog(props))
const viewedID = ref<string>()
const reportView = createViewReporter()
const detailSource = computed(() => viewedRecord(props, viewedID.value))
const detailResult = shallowRef<DetailResult>()
const detailAttempt = ref(0)
const viewed = computed(() => resolvedDetail(detailSource.value, detailResult.value))
watch([detailSource, detailAttempt], ([row], _, onCleanup) => {
  detailResult.value = undefined
  if (!row?.detailUrl) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  void loadDetail(row, request.signal).then(data => {
    if (!request.signal.aborted) detailResult.value = data
  })
})
function retryDetail() {
  if (detailResult.value?.refresh) {
    dialog.value?.close()
    void actions.refresh(props, false)
  } else detailAttempt.value++
}
const fileSizes = shallowRef<{ row: ListRecord, sizes: Record<string, number> }>()
function detailFields(fields: typeof readableDetail.value) {
  return fields.map(field => {
    const row = viewed.value
    const value = row?.values[field.key]
    const media = row?.fileInfo?.[field.key]
    const source = field.upload ? recordMediaSource(value) : ''
    return {
      field, value, label: localized(locale.value.language, field.label, field.labels),
      source, previewSource: media?.preview ? recordFilePreviewURL(source) : source,
      preview: media?.preview ?? field.upload?.preview, mime: media?.mime,
      size: media?.size ?? (fileSizes.value?.row === row ? fileSizes.value?.sizes[field.key] : undefined),
      primaryURL: media?.preview ? recordFilePreviewURL(source, 'primary') : '',
      link: recordFieldHref(row?.fieldLinks?.[field.key], field.externalLink),
    }
  })
}
const dialog = ref<HTMLDialogElement | null>(null)
let backdrop = false
const detail = computed(() => slots[recordDetailSlot(props.resource.key)] as Component | undefined)
watch([viewed, detail], ([row, customDetail], _, onCleanup) => {
  if (customDetail || !row?.fileInfo) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  void loadRecordFileSizes(row, request.signal, props.resource.fields).then(sizes => {
    if (!request.signal.aborted) fileSizes.value = { row, sizes }
  })
})
const attachments = shallowRef<RecordAttachments | null>(null)
const attachmentsLink = computed(() => viewed.value && !detail.value && props.detailAttachments
  ? recordAttachmentsURL(props.resource.url, viewed.value.id) : '')
watch([attachmentsLink, viewed], ([link], _, onCleanup) => {
  attachments.value = null
  if (!link) return
  const request = new AbortController()
  onCleanup(() => request.abort())
  void loadRecordAttachments(link, request.signal).then(result => {
    if (!request.signal.aborted) attachments.value = result
  })
})
const gallery = computed(() => attachments.value?.link === attachmentsLink.value ? attachments.value : null)
function dismissBackdrop(event: MouseEvent) {
  const dismiss = backdrop && isDialogBackdrop(event)
  backdrop = false
  if (dismiss) dialog.value?.close()
}
function closeDetail() {
  // Ignore a queued close from the previous opening of this dialog.
  if (dialog.value?.open) return
  backdrop = false
  viewedID.value = undefined
}
const imagePreview = ref<InstanceType<typeof ImagePreview>>()
function previewImage(label: string, fullSize?: string) {
  return { label: t('Open image: {name}', { name: label }), open: (src: string, alt: string) => imagePreview.value?.show(fullSize || src, alt) }
}


const eligible = computed(() => selectableRows(props))
const selection = shallowRef(new Set<string>())
const selected = computed(() => eligible.value.filter(row => selection.value.has(row.id)))
const selectedForTrash = computed(() => selected.value.filter(row => row.deleteUrl))
const selectedForRestore = computed(() => selected.value.filter(row => row.restoreUrl))
const selectedForUpdate = computed(() => selected.value.filter(row => row.editUrl))
const checks = computed(() => exportChecks(props, exportState.value.ids, eligible.value, selected.value))
const blocked = computed(() => state.value.busy || state.value.needsRefresh)
watch([() => props.rows, () => props.bulkTrashUrl, () => props.bulkRestoreUrl, () => props.bulkUpdates], () => { selection.value = new Set() }, { flush: 'sync' })
function changeCheck(event: Event, id?: string) {
  const control = event.target as HTMLInputElement
  if (exportState.value.ids) {
    if (!exporter.toggle(id ? [id] : checks.value.page, control.checked, props.exportMaxSelected!)) {
      control.checked = id ? checks.value.checked.has(id) : checks.value.all
      control.indeterminate = !id && checks.value.some
    }
  } else if (!id) selection.value = new Set(control.checked ? checks.value.page : [])
  else {
    const ids = new Set(selection.value)
    if (control.checked) ids.add(id)
    else ids.delete(id)
    selection.value = ids
  }
}
function trashSelected(event: MouseEvent) {
  const trigger = event.currentTarget instanceof HTMLElement ? event.currentTarget : undefined
  void actions.confirmTrashSelected(props, selected.value, trigger)
}
function restoreSelected(event: MouseEvent) {
  const rows = selectedForRestore.value
  void confirmBatch(event.currentTarget, t('Restore'), rows.length, selected.value.length, () => void actions.restoreSelected(props, rows))
}

function updateSelected(event: MouseEvent, action: BulkUpdateAction) {
  const rows = selectedForUpdate.value
  void confirmBatch(event.currentTarget, localized(locale.value.language, action.label, action.labels),
    rows.length, selected.value.length, () => void actions.updateSelected(props, action, rows))
}

function filter(event: Event) {
  if (!state.value.busy && event.currentTarget instanceof HTMLFormElement) {
    router.get(listFilterURL(props, new FormData(event.currentTarget), gridQueryHint(layoutState.value)))
  }
}

function search(term: string) {
  if (!state.value.busy && searchField.value) {
    const filters = listSearchFilters(props.filters ?? {}, searchField.value.key, term)
    router.get(pageURL({ ...props, filters }, gridQueryHint(layoutState.value)), {}, {
      onBeforeUpdate: term.trim() ? undefined : afterListReset(props.resource, 'search'),
    })
  }
}

function submitSearch(event: Event) {
  if (event.currentTarget instanceof HTMLFormElement) {
    search(String(new FormData(event.currentTarget).get('search') ?? ''))
  }
}

function resetFilters() {
  if (!state.value.busy && !navigating.value && !layoutState.value.busy) {
    const filters = appliedSearchFilters(props)
    router.get(pageURL({ ...props, filters }, gridQueryHint(layoutState.value)), {}, {
      onBeforeUpdate: afterListReset(props.resource, 'filters'),
    })
  }
}

function removeFilter(key: string, index: number) {
  if (state.value.busy || navigating.value || layoutState.value.busy) return
  router.get(withoutListFilter(props, key, gridQueryHint(layoutState.value)), {}, {
    onBeforeUpdate: afterListReset(props.resource, 'filters', index),
  })
}

function changeSort(sort: GridSort) {
  router.get(pageURL({ ...props, sort }, gridQueryHint(layoutState.value)), {}, { preserveState: true, preserveScroll: true })
}

function navigate(url: string) { router.get(url, {}, { preserveScroll: true }) }

onMounted(() => { if (props.openRecord) view(props.openRecord) })
watch(() => props.openRecord?.id, () => { if (props.openRecord) view(props.openRecord) })
watch([detailSource, viewed], ([row, record]) => {
  if (record || !row) reportView(record)
})
watch(() => detailSource.value?.id, (id, _, cleanup) => {
  if (!id || !dialog.value) return dialog.value?.close()
  const restore = feedbackWithin(dialog.value)
  if (restore) cleanup(restore)
})

function startAction(control: ActionControl, trigger: HTMLElement) {
  void actions.beginAction(props, control, trigger)
}
function view(row: ListRecord) {
  void rememberRecord(props, props.resource.key, row.id)
  detailResult.value = undefined
  if (row.detailUrl) detailAttempt.value++
  viewedID.value = row.id
  dialog.value?.showModal()
}

function actionLabel(kind: RowAction) {
  return t(kind === 'view' ? 'View' : kind === 'edit' ? 'Edit' : kind === 'restore' ? 'Restore'
    : props.resource.softDelete ? 'Move to trash' : 'Delete')
}
</script>

<template>
  <Shell v-bind="props" :title="title" :active="resource.url">
    <header class="flint-heading">
      <div class="flint-list-title">
        <h1 tabindex="-1" data-flint-list-heading>{{ title }}</h1>
        <span v-if="total >= 0" class="flint-list-total" :title="recordCount(locale.language, total)">{{ total.toLocaleString(locale.language) }}</span>
      </div>
      <div v-if="props.slots?.['resource.header.actions']?.length" class="flint-heading-actions">
        <ShellSlots :entries="props.slots?.['resource.header.actions']" :props="{ ...props, resource }" />
        <a v-if="titleAction?.url" class="flint-button" :href="titleAction.url">
          <Icon name="plus" />{{ localized(locale.language, titleAction.label, titleAction.labels) }}
        </a>
        <p v-else-if="titleAction" class="flint-list-title-hint">{{ localized(locale.language, titleAction.label, titleAction.labels) }}</p>
        <a v-else-if="resource.canCreate" data-flint-form-trigger="" data-flint-create="" @click="openResourceForm($event, router, props, locale.language)" class="flint-button" :href="resource.url + '/create' + formSuffix">
          <Icon name="plus" />{{ t('New record') }}
        </a>
      </div>
      <template v-else>
        <a v-if="titleAction?.url" class="flint-button" :href="titleAction.url">
          <Icon name="plus" />{{ localized(locale.language, titleAction.label, titleAction.labels) }}
        </a>
        <p v-else-if="titleAction" class="flint-list-title-hint">{{ localized(locale.language, titleAction.label, titleAction.labels) }}</p>
        <a v-else-if="resource.canCreate" data-flint-form-trigger="" data-flint-create="" @click="openResourceForm($event, router, props, locale.language)" class="flint-button" :href="resource.url + '/create' + formSuffix">
          <Icon name="plus" />{{ t('New record') }}
        </a>
      </template>
    </header>
    <ShellSlots :entries="props.slots?.['resource.index.before']" :props="{ ...props, resource }" />
    <section :key="gridScope(props)" class="flint-panel flint-list" :data-compact-actions="resource.compactActions || undefined" :aria-label="title">
      <div class="flint-list-toolbar" :data-tools-open="moreTools || undefined">
        <form v-if="searchField" class="flint-list-search" role="search" @keydown="preventRepeatedEnter"
              :key="searchField.key + ':' + searchValue" @submit.prevent="submitSearch">
          <input autocomplete="off" type="search" name="search" v-model="searchDraft"
                 :aria-label="localized(locale.language, searchField.label, searchField.labels)"
                 :placeholder="localized(locale.language, searchField.label, searchField.labels)">
          <Icon name="search" />
          <button class="flint-button flint-button-secondary" type="submit" :disabled="state.busy">{{ t('Search') }}</button>
          <button class="flint-list-clear" type="button" :disabled="state.busy" :data-applied="!!searchValue || undefined"
                  :aria-label="t('Clear search')" :title="t('Clear search')" @click="search('')"><Icon name="close" /></button>
        </form>
        <button v-if="filterFields.length" class="flint-button flint-button-secondary" type="button"
                :aria-expanded="filtersOpen" :aria-label="t('Filters')" :title="t('Filters')" aria-controls="flint-list-filters" @keydown="preventRepeatedEnter"
                :aria-description="t('Active filters: {count}', { count: filterCount })" @click="filtersOpen = !filtersOpen">
          <Icon name="filters" /><span class="flint-tool-text">{{ t('Filters') }}</span>
          <span v-if="filterCount" class="flint-filter-count" aria-hidden="true">{{ filterCount }}</span>
        </button>
        <GridControls v-if="columns.length" :grid="grid" :state="layoutState" :columns="gridColumns" :busy="state.busy || editingCells > 0" />
        <button class="flint-button flint-button-secondary flint-list-tool" type="button" :disabled="state.busy"
                :aria-label="t('Refresh')" :title="t('Refresh')" @click="actions.refresh(props, !batchSelection)">
          <Icon name="refresh" /><span>{{ t('Refresh') }}</span>
        </button>
        <button type="button" class="flint-button flint-button-secondary flint-list-more" :aria-expanded="moreTools"
          :title="t('More tools')" :aria-label="t('More tools')" @click="moreTools = !moreTools">
          <Icon name="more" />
        </button>
        <button
          v-if="batchEdit && !batchSelection && !exportState.ids"
          class="flint-button flint-button-secondary"
          type="button"
          :disabled="blocked || navigating || editingCells > 0"
          data-batch-toggle="" :aria-label="t('Batch edit')" :title="t('Batch edit')"
          @click="batchSelection = selected.map(row => row.id)"
        >
          <Icon name="pencil" /><span class="flint-tool-text">{{ t('Batch edit') }}</span>
        </button>
        <button v-if="importPreviewUrl && importFormats?.length" type="button" class="flint-button flint-button-secondary"
                aria-haspopup="dialog" data-list-extra="" :disabled="exportBusy" @click="moreTools = true; importTrigger = $event.currentTarget as HTMLButtonElement">
          <Icon name="upload" />{{ t('Import') }}
        </button>
        <ExportControls v-if="exportKey" :key="exportKey" :list="props" :exporter="exporter" :reveal-tools="() => { moreTools = true }"
          :state="exportState" :busy="exportBusy" :columns="gridColumns" :layout="layoutState.layout" />
      </div>
      <div v-if="filterCount" class="flint-filter-strip">
        <div class="flint-active-filters" role="group" :aria-label="t('Active filters')">
          <button v-for="(filter, index) in result.activeFilters" :key="filter.key" type="button"
                  :aria-label="t('Remove filter {name}', { name: filter.label })" :aria-description="filter.value || undefined"
                  :aria-disabled="state.busy || navigating || layoutState.busy"
                  @keydown="preventRepeatedEnter" @click="removeFilter(filter.key, index)">
            <span>{{ filter.label }}<template v-if="filter.value"> · <strong>{{ filter.value }}</strong></template></span>
            <Icon name="close" />
          </button>
        </div>
        <button v-if="!filtersOpen" class="flint-filter-reset" type="button"
          @keydown="preventRepeatedEnter" :aria-disabled="state.busy || navigating || layoutState.busy"
          @click="resetFilters">{{ t('Reset filters') }}</button>
      </div>
      <div v-if="!batchSelection && !exportState.ids && selected.length" class="flint-list-bulk" role="group" :aria-label="t('Selected records')">
        <strong aria-live="polite">{{ t('Selected: {count}', { count: selected.length }) }}</strong>
        <div class="flint-bulk-actions">
          <button v-if="bulkTrashUrl && selectedForTrash.length" class="flint-button flint-button-secondary" type="button" :disabled="blocked" @click="trashSelected">
            {{ t('Move selected to trash ({count})', { count: selectedForTrash.length }) }}
          </button>
          <button v-if="bulkRestoreUrl && selectedForRestore.length" class="flint-button flint-button-secondary" type="button" :disabled="blocked" @click="restoreSelected">
            {{ t('Restore selected ({count})', { count: selectedForRestore.length }) }}
          </button>
          <template v-if="selectedForUpdate.length">
            <button v-for="action in bulkUpdates" :key="action.url" class="flint-button flint-button-secondary" type="button"
              :disabled="blocked" @click="updateSelected($event, action)">
              {{ localized(locale.language, action.label, action.labels) }} ({{ selectedForUpdate.length }})
            </button>
          </template>
          <ActionButtons :controls="recordActionControls(catalog, selected, locale.language)" :blocked="blocked" @start="startAction" />
          <button v-if="batchEdit" class="flint-button flint-button-secondary" type="button" :disabled="blocked || editingCells > 0"
            data-batch-open-selected="" @click="batchSelection = selected.map(row => row.id)">
            <Icon name="pencil" />{{ t('Batch edit') }} ({{ selected.length }})
          </button>
        </div>
        <button class="flint-button flint-button-secondary" type="button" :disabled="state.busy"
          @click="selection = new Set()">{{ t('Clear selection') }}</button>
      </div>
      <form v-if="filterFields.length" id="flint-list-filters" @keydown="preventRepeatedEnter" :key="JSON.stringify(filters)" class="flint-filters"
            :hidden="!filtersOpen" @submit.prevent="filter">
        <input v-if="searchField" type="hidden" :name="'filter.' + searchField.key" :value="searchValue">
        <div class="flint-filter-fields">
          <template v-for="field in filterFields" :key="field.key">
            <label v-if="field.kind === 'toggle'" class="flint-filter-toggle">
              <input :id="'filter-' + field.key" :name="'filter.' + field.key" type="checkbox"
                     value="true" :checked="toggleChecked(filters?.[field.key], field.defaultChecked)">
              {{ localized(locale.language, field.label, field.labels) }}
            </label>
            <div v-else-if="isRangeFilterKind(field.kind)" class="flint-field">
              <label :for="'filter-' + field.key + '-from'">{{ localized(locale.language, field.label, field.labels) }}</label>
              <div class="flint-range-filter">
                <input :id="'filter-' + field.key + '-from'" :name="'filter.' + field.key + '.from'"
                       :type="field.kind === 'date_range' ? 'date' : 'text'"
                       :inputmode="field.kind === 'int_range' ? 'numeric' : field.kind === 'decimal_range' || field.kind === 'number_range' ? 'decimal' : undefined"
                       :placeholder="t('From')" :aria-label="localized(locale.language, field.label, field.labels) + ' — ' + t('From')"
                       v-model="rangeDraft[field.key].from">
                <span aria-hidden="true">–</span>
                <input :id="'filter-' + field.key + '-to'" :name="'filter.' + field.key + '.to'"
                       :type="field.kind === 'date_range' ? 'date' : 'text'"
                       :inputmode="field.kind === 'int_range' ? 'numeric' : field.kind === 'decimal_range' || field.kind === 'number_range' ? 'decimal' : undefined"
                       :placeholder="t('To')" :aria-label="localized(locale.language, field.label, field.labels) + ' — ' + t('To')"
                       v-model="rangeDraft[field.key].to">
              </div>
            </div>
            <div v-else class="flint-field">
              <label :for="'filter-' + field.key">{{ localized(locale.language, field.label, field.labels) }}</label>
              <select v-if="field.choices" :id="'filter-' + field.key" :name="'filter.' + field.key"
                      v-model="filterDraft[field.key]">
                <option value="">{{ t('Any') }}</option>
                <option v-for="choice in field.choices" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
              </select>
              <input v-else :id="'filter-' + field.key" :name="'filter.' + field.key"
                     :type="field.kind === 'date' ? 'date' : 'text'" v-model="filterDraft[field.key]"
                     :inputmode="field.kind === 'integer' ? 'numeric' : field.kind === 'decimal' || field.kind === 'float' ? 'decimal' : undefined">
            </div>
          </template>
        </div>
        <div class="flint-filter-actions">
          <button class="flint-button flint-button-secondary" type="submit" :disabled="state.busy">{{ t('Apply filters') }}</button>
          <button v-if="filterCount" class="flint-button flint-button-secondary" type="button" :disabled="state.busy"
                  @click="resetFilters">{{ t('Reset filters') }}</button>
        </div>
      </form>
      <p v-if="state.message" class="flint-list-message" :data-error="state.error || undefined">{{ t(state.message) }}</p>
      <section v-if="state.conflict && changes.length" class="flint-conflict flint-list-conflict" aria-labelledby="flint-list-conflict-title">
        <h2 id="flint-list-conflict-title">{{ t('Record changed') }}</h2>
        <div class="flint-table-wrap">
          <table class="flint-table">
            <thead>
              <tr>
                <th scope="col">{{ t('Field') }}</th>
                <th scope="col">{{ t('Previous value') }}</th>
                <th scope="col">{{ t('Current value') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="field in changes" :key="field.key">
                <th scope="row">{{ localized(locale.language, field.label, field.labels) }}</th>
                <td>{{ display(state.conflict.before.values[field.key], locale.language, field.currency) }}</td>
                <td>{{ display(state.conflict.current.values[field.key], locale.language, field.currency) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </section>
      <BatchEditor
        v-if="batchSelection"
        :edit="batchEdit"
        :rows="result.rows"
        :selected-ids="batchSelection"
        :row-label="row => recordTitle(resource, row as ListRecord) || batchEditRowLabel(row)"
        :on-refresh="() => actions.refresh(props, false)"
        :on-close="() => { batchSelection = undefined }"
      />
      <template v-else>
      <div v-if="result.empty.icon" class="flint-list-empty-icon"><Icon :name="result.empty.icon" /></div>
      <component :is="gridScroll ? InfiniteScroll : 'div'"
        v-bind="gridScroll ? { data: 'gridScroll', manual: !gridAutoLoad, onlyNext: true, preserveUrl: true } : {}">
      <DataGrid
        :columns="gridColumns" :layout="layoutState.layout" :on-layout-change="grid.update"
        :summary-fields="resource.presentation?.grid?.summaryFields" :translate="t"
        :narrow-mode="layoutState.narrowMode" :on-narrow-mode-change="grid.setNarrowMode"
        :resize-label="column => t('Resize {name}', { name: column.label })"
        :sort="sort" :on-sort="changeSort"
        :rows="result.rows" :busy="state.busy || navigating" :empty-label="result.empty.label" :actions-label="t('Actions')">
        <template v-if="checks.page.size" #leadingHeader>
          <label class="flint-list-pick"><input class="flint-list-select" type="checkbox" :aria-label="t(gridScroll ? 'Select all loaded records' : 'Select all on this page')"
            :disabled="exportState.ids ? exportBusy : blocked" :checked="checks.all" :indeterminate.prop="checks.some"
            @change="changeCheck($event)"></label>
        </template>
        <template v-if="checks.page.size" #leadingCell="{ row }">
          <label v-if="checks.page.has(row.id)" class="flint-list-pick"><input class="flint-list-select" type="checkbox" :aria-label="t('Select record {id}', { id: row.id })"
            :disabled="exportState.ids ? exportBusy : blocked" :checked="checks.checked.has(row.id)" @change="changeCheck($event, row.id)"></label>
        </template>
        <template #cell="{ row, column }">
          <GridImage v-if="column.image" :value="typeof row.values[column.key] === 'string' ? row.values[column.key] as string : null" :display="column.image" :alt="column.label" :preview="previewImage(column.label)" />
          <div v-else-if="row.fileInfo?.[column.key] && recordMediaSource(row.values[column.key])" class="flint-list-file-preview">
            <GridImage v-if="row.fileInfo[column.key]?.preview === 'image'" :value="recordFilePreviewURL(recordMediaSource(row.values[column.key]))"
              display="image" :alt="column.label" :preview="previewImage(column.label, recordFilePreviewURL(recordMediaSource(row.values[column.key]), 'primary'))" />
            <div>
              <div class="flint-list-file-links">
                <a v-if="row.fileInfo[column.key]?.preview" :href="recordFilePreviewURL(recordMediaSource(row.values[column.key]), 'primary')"
                  target="_blank" rel="noopener">{{ t('Open file') }}</a>
                <a :href="recordMediaSource(row.values[column.key])" download>{{ t('Download') }}</a>
              </div>
              <small v-if="row.fileInfo[column.key]?.mime || row.fileInfo[column.key]?.size !== undefined" class="flint-file-meta">{{
                [row.fileInfo[column.key]?.mime, row.fileInfo[column.key]?.size === undefined ? '' :
                  recordFileSize(row.fileInfo[column.key].size ?? 0, locale.language)].filter(Boolean).join(' · ')
              }}</small>
            </div>
          </div>
          <a v-else-if="typeof row.values[column.key] === 'string' && row.values[column.key] && columns.some(field => field.key === column.key && field.upload)"
             :href="String(row.values[column.key])" download>{{ t('Download') }}</a>
          <a v-else-if="recordFieldHref(row.fieldLinks?.[column.key], fieldsByKey.get(column.key)?.externalLink)"
             :href="recordFieldHref(row.fieldLinks?.[column.key], fieldsByKey.get(column.key)?.externalLink)"
             :referrerpolicy="fieldsByKey.get(column.key)?.externalLink ? 'no-referrer' : undefined">
            {{ display(row.values[column.key], locale.language, fieldsByKey.get(column.key)?.currency, undefined, fieldsByKey.get(column.key)?.kind) }}
          </a>
          <InlineEdit v-else :track-editor="trackEditor" :row="row" :field="fieldsByKey.get(column.key)!" :blocked="blocked" :choices="props.inlineChoices?.[column.key]">
            <span v-if="typeof row.values[column.key] === 'boolean'" class="flint-list-boolean" :data-value="String(row.values[column.key])">
              <Icon :name="row.values[column.key] ? 'check' : 'close'" />{{ display(row.values[column.key], locale.language) }}
            </span>
            <RecordValue v-else :field="fieldsByKey.get(column.key)!" :value="row.values[column.key]" />
          </InlineEdit>
        </template>
        <template #actions="{ row }">
          <div class="flint-list-actions" :data-viewing="detailSource?.id === row.id || undefined">
            <component v-for="group in rowActionGroups(resource, row, readableDetail.length > 0 || !!detailAttachments)" :key="String(group.overflow)"
              :is="group.overflow ? RowActions : 'span'" v-bind="group.overflow ? { label: t('Row actions') } : { class: 'flint-inline-actions' }">
              <template v-if="group.overflow">
                <ActionButtons menu :controls="recordActionControls(catalog, row, locale.language)" :blocked="blocked" @start="startAction" />
                <button v-for="action in row.rowActions" :key="action.url" type="button" class="flint-list-action"
                  :disabled="blocked" @click="actions.runAction(props, row, action)">
                  {{ localized(locale.language, action.label, action.labels) }}
                </button>
              </template>
              <component v-for="kind in group.actions" :key="kind" :is="kind === 'edit' ? 'a' : 'button'"
                class="flint-list-action" :class="{ 'flint-list-action-danger': kind === 'delete' }"
                v-bind="kind === 'edit' && row.editUrl ? { href: row.editUrl + formSuffix, 'data-flint-form-trigger': row.id } : { type: 'button', disabled: kind !== 'view' && blocked }"
                :aria-label="actionLabel(kind)" :title="actionLabel(kind)"
                @click="kind === 'edit' ? openResourceForm($event, router, props, locale.language, row)
                  : kind === 'view' ? view(row) : kind === 'restore' ? actions.restore(props, row)
                  : kind === 'delete' ? actions.confirmRemove(props, row, rowActionTrigger($event.currentTarget as HTMLElement)) : undefined">
                <Icon :name="kind === 'view' ? 'eye' : kind === 'edit' ? 'pencil' : kind === 'restore' ? 'refresh' : 'trash'" />
                <template v-if="group.overflow">{{ actionLabel(kind) }}</template>
              </component>
            </component>
            <a v-if="row.duplicateUrl" class="flint-list-action" :href="row.duplicateUrl"
               :aria-label="t('Create from record')" :title="t('Create from record')"><Icon name="plus" /></a>
          </div>
        </template>
      </DataGrid>
        <template v-if="gridScroll" #next="{ fetch, hasMore, loading }">
          <div v-if="hasMore" class="flint-pagination">
            <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy || loading"
              @click="fetch()">{{ t('Load more') }}</button>
          </div>
        </template>
      </component>
      <p v-if="result.empty.hint" class="flint-list-empty-hint">{{ result.empty.hint }}</p>
      </template>
      <div class="flint-list-footer">
        <span v-if="total >= 0" class="flint-count">{{ recordCount(locale.language, total) }}</span>
        <Pager v-if="pager" :pager="pager" :page-size="pageSize" :busy="state.busy"
          :label="t('Pagination')" :previous-label="t(gridPager?.refresh && total >= 0 ? 'Back to results' : 'Previous')" :next-label="t('Next')"
          :size-label="t('Rows per page')" :restart-label="t('First page')" :on-navigate="navigate" />
      </div>
    </section>
    <ShellSlots :entries="props.slots?.['resource.index.after']" :props="{ ...props, resource }" />
    <dialog ref="dialog" :data-surface="resource.presentation?.view" :data-size="resource.presentation?.viewLayout?.size" class="flint-list-dialog flint-record-detail" aria-labelledby="flint-list-record-title"
            @pointerdown="backdrop = $event.button === 0 && isDialogBackdrop($event)" @click="dismissBackdrop" @close="closeDetail">
      <header>
        <div>
          <p class="flint-record-detail-context">{{ title }}<span v-if="viewed"> #{{ viewed.id }}</span></p>
          <h2 id="flint-list-record-title">{{ recordTitle(resource, viewed) ?? t('View record') }}</h2>
        </div>
        <button class="flint-list-action" type="button" :aria-label="t('Close')" :title="t('Close')" @click="dialog?.close()">
          <Icon name="close" />
        </button>
      </header>
      <template v-if="detailSource && !viewed">
        <p v-if="detailResult?.source !== detailSource" role="status">{{ t('Loading…') }}</p>
        <div v-else role="alert">
          <p>{{ t(detailResult.refresh ? 'Refresh the list before continuing.' : 'Could not load the record.') }}</p>
          <button type="button" class="flint-button" @click="retryDetail">{{ t(detailResult.refresh ? 'Refresh list' : 'Retry') }}</button>
        </div>
      </template>
      <component :is="detail" v-if="viewed && detail" :key="viewed.id" v-bind="recordDetailProps(viewed, readableDetail)" />
      <DetailLayout v-else-if="viewed" :key="viewed.id" :layout="resource.presentation?.viewLayout" :relations-url="viewed.relationsUrl"
                    :fields="readableDetail" :history-url="viewed.historyUrl" :refresh-record="() => actions.refresh(props, false)" v-slot="{ group }">
        <dl :data-columns="group.columns">
          <div v-for="item in detailFields(group.fields)" :key="item.field.key" :data-field-key="item.field.key"
               :data-featured="resource.presentation?.previewField === item.field.key && !!item.source || undefined">
            <dt>{{ item.label }}</dt>
            <dd>
              <GridImage v-if="item.field.display" :value="typeof item.value === 'string' ? item.value : null" :display="item.field.display"
                :alt="item.label" detail :preview="previewImage(item.label)" />
              <div v-else-if="item.source" class="flint-record-media">
                <video v-if="item.preview === 'video'" :src="item.previewSource" controls playsinline
                  preload="metadata" :aria-label="item.label" />
                <audio v-else-if="item.preview === 'audio'" :src="item.source" controls
                  preload="metadata" :aria-label="item.label" />
                <GridImage v-else-if="item.preview === 'image' && item.previewSource !== item.source"
                  :value="item.previewSource" display="image" :alt="item.label" detail :preview="previewImage(item.label, recordFilePreviewURL(item.source, 'primary'))" />
                <img v-else-if="item.preview === 'image'" :src="item.source" :alt="item.label" loading="lazy" />
                <a v-if="item.primaryURL" :href="item.primaryURL" target="_blank" rel="noopener">{{ t('Open file') }}</a>
                <a :href="item.source" download>{{ t('Download') }}</a>
              </div>
              <a v-else-if="item.link" :href="item.link" :referrerpolicy="item.field.externalLink ? 'no-referrer' : undefined"><RecordValue :field="item.field" :value="item.value" /></a>
              <RecordValue v-else :field="item.field" :value="item.value" />
              <small v-if="item.mime" class="flint-file-meta">{{ item.mime }}</small>
              <small v-if="item.size !== undefined" class="flint-file-meta">{{ recordFileSize(item.size, locale.language) }}</small>
            </dd>
          </div>
        </dl>
      </DetailLayout>
      <RepeaterPreview v-if="!detail && viewed?.repeaterUrl"
                       :key="`repeaters-${viewed.id}:${viewed.revision}`" :url="viewed.repeaterUrl" />
      <section v-if="attachmentsLink" class="flint-record-attachments" :aria-label="t('Attachments')">
        <h3>{{ t('Attachments') }}</h3>
        <p v-if="!gallery" role="status">{{ t('Loading attachments…') }}</p>
        <p v-else-if="gallery.failed" role="status">{{ t('Could not load attachments.') }}</p>
        <p v-else-if="!gallery.items.length">{{ t('No media attachments.') }}</p>
        <ul v-else>
          <li v-for="item in gallery.items" :key="item.id">
            <video v-if="item.kind === 'video'" :src="item.url" controls playsinline preload="none" :aria-label="item.label" />
            <a v-else-if="item.kind === 'file'" :href="item.url" download>{{ item.label }}</a>
            <a v-else-if="item.openInNewTab === true" :href="item.url" target="_blank" rel="noopener"
              :aria-label="t('Open image: {name}', { name: item.label })">
              <img :src="item.url" :alt="item.label" loading="lazy" />
            </a>
            <button v-else type="button" aria-haspopup="dialog" :aria-label="t('Open image: {name}', { name: item.label })"
              @click="imagePreview?.show(item.url, item.label)">
              <img :src="item.url" :alt="item.label" loading="lazy" />
            </button>
            <span v-if="item.kind !== 'file'">{{ item.label }}</span>
          </li>
        </ul>
      </section>
      <ShellSlots v-if="viewed" :entries="props.slots?.['resource.detail']" :props="{ ...props, resource, record: viewed }" />
      <footer v-if="viewed && (viewed.editUrl || viewed.recordActions?.length)" class="flint-detail-actions">
        <ActionButtons :controls="recordActionControls(catalog, viewed, locale.language)" :blocked="blocked" @start="startAction" />
        <a v-if="viewed.editUrl" class="flint-button" :href="viewed.editUrl + formSuffix"
           @click="openResourceForm($event, router, props, locale.language, viewed)">
          <Icon name="pencil" />{{ t('Edit') }}
        </a>
      </footer>
    </dialog>
    <ImportDialog v-if="importTrigger && importPreviewUrl && importFormats?.length" :key="importPreviewUrl"
      :trigger="importTrigger" :url="importPreviewUrl" :queue-url="importQueueUrl" :formats="importFormats" :max-bytes="importMaxBytes"
      :apply-url="importApplyUrl" @close="closeImport" />
    <ActionDialog v-if="state.actionForm" :draft="state.actionForm" :busy="state.busy" @cancel="actions.cancelAction"
                  @change="actions.changeActionField" @submit="actions.submitAction(props)" />
    <ImagePreview ref="imagePreview" />
  </Shell>
</template>
