<script setup lang="ts">
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch } from 'vue'

import type { BatchEditColumn, BatchEditDescriptor, FieldValue } from '../shared/contracts.ts'
import {
  batchEditRowLabel,
  batchEditTarget,
  batchFillScope,
  batchRowsUnavailable,
  type BatchEditorRequestFn,
  createBatchEditor,
  formatBatchValue,
  type BatchEditRefreshReason,
  type BatchEditRowMeta,
} from '../shared/batchEditor.ts'
import '../shared/batchEditor.css'
import { confirmAction } from '../shared/feedback.ts'
import { currencyInputHint, display } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { useDraftGuard } from './composables.ts'
import Alert from './Alert.vue'
import Badge from './Badge.vue'
import Button from './Button.vue'
import { useLocale } from './locale.ts'
import Modal from './Modal.vue'

const props = defineProps<{
  edit?: BatchEditDescriptor | null
  rows: ReadonlyArray<BatchEditRowMeta>
  selectedIds?: string[]
  request?: BatchEditorRequestFn
  onRefresh?: (reason: BatchEditRefreshReason) => void | Promise<BatchEditDescriptor | null | undefined | void>
  rowLabel?: (row: BatchEditRowMeta) => string
  onClose?: () => void
}>()

const { locale, t } = useLocale()
const container = ref<HTMLElement | null>(null)

function defaultFillValue(col: BatchEditColumn | undefined): FieldValue {
  if (!col) return ''
  if (col.kind === 'boolean') return false
  if (col.kind === 'select') return col.choices?.[0]?.value ?? ''
  return ''
}

function parseCellInput(col: BatchEditColumn, raw: string): FieldValue {
  if (raw === '' && col.nullable && !col.required) return null
  return raw
}

let controller = createBatchEditor(props.edit, {
  request: props.request,
  collectionUrl: props.edit?.applyUrl,
  onRefresh: reason => props.onRefresh?.(reason),
})
const state = shallowRef(controller.getState())
let unsub = controller.subscribe(() => { state.value = controller.getState() })

let target = batchEditTarget(props.edit)
watch([() => props.edit, () => batchEditTarget(props.edit)], ([next, key]) => {
  if (!key || key === target) return controller.sync(next)
  target = key
  unsub()
  controller.dispose()
  controller = createBatchEditor(next, {
    request: props.request,
    collectionUrl: next?.applyUrl,
    onRefresh: reason => props.onRefresh?.(reason),
  })
  state.value = controller.getState()
  unsub = controller.subscribe(() => { state.value = controller.getState() })
})

watch(() => state.value.write.validation, count => {
  if (count > 0) void nextTick(() => focusFirstInvalid(container.value))
})

useDraftGuard(() => state.value.hasDraft || state.value.write.busy)

onScopeDispose(() => {
  unsub()
  controller.dispose()
})

const descriptor = computed(() => state.value.descriptor)
const columns = computed(() => descriptor.value?.columns ?? [])
const fillKey = ref<string>(columns.value[0]?.key ?? '')
const activeFillCol = computed(() => columns.value.find(c => c.key === fillKey.value) ?? columns.value[0])
const fillValue = shallowRef<FieldValue>(defaultFillValue(activeFillCol.value))

watch(columns, cols => {
  if (!cols.length) return
  if (!cols.some(c => c.key === fillKey.value)) {
    fillKey.value = cols[0].key
    fillValue.value = defaultFillValue(cols[0])
  }
}, { immediate: true })

const editableRowIds = computed(() => props.rows.filter(r => !!descriptor.value?.rows?.[r.id]).map(r => r.id))
const unavailable = computed(() => batchRowsUnavailable(state.value, editableRowIds.value))
watch(unavailable, hidden => {
  if (hidden) controller.closePreview()
})
const group = ref('')
const scope = computed(() => batchFillScope(props.rows, editableRowIds.value, props.selectedIds, group.value))
const rowMap = computed(() => new Map(props.rows.map(r => [r.id, r])))
const colMap = computed(() => new Map(columns.value.map(c => [c.key, c])))

function labelFor(row: BatchEditRowMeta): string {
  return props.rowLabel ? props.rowLabel(row) : batchEditRowLabel(row)
}

function onFillColumnChange(event: Event) {
  const key = (event.target as HTMLSelectElement).value
  fillKey.value = key
  fillValue.value = defaultFillValue(columns.value.find(c => c.key === key))
}

function applyFill() {
  const col = activeFillCol.value
  if (!col) return
  const { targets } = scope.value
  if (!targets.length) return
  const value = col.kind === 'boolean'
    ? Boolean(fillValue.value)
    : parseCellInput(col, fillValue.value == null ? '' : String(fillValue.value))
  controller.fillColumn(col.key, value, targets)
}

function handleCellKeydown(event: KeyboardEvent, rowId: string, colKey: string) {
  if (event.key === 'Escape') {
    event.preventDefault()
    controller.revertCell(rowId, colKey)
  } else if (event.key === 'Enter') {
    event.preventDefault()
    ;(event.currentTarget as HTMLElement).blur()
  }
}

function handleDiscard() {
  if (!state.value.hasDraft) return
  void confirmAction({
    title: t('Discard unsaved changes?'),
    message: t('Edited rows: {count}', { count: state.value.dirtyRowCount }),
    confirmLabel: t('Discard changes'),
    cancelLabel: t('Cancel'),
    danger: true,
  }).then(confirmed => {
    if (confirmed) controller.discardAll()
  })
}

function handleClose() {
  if (!props.onClose) return
  if (!state.value.hasDraft) {
    props.onClose()
    return
  }
  void confirmAction({
    title: t('Discard unsaved changes?'),
    message: t('Edited rows: {count}', { count: state.value.dirtyRowCount }),
    confirmLabel: t('Discard changes'),
    cancelLabel: t('Cancel'),
    danger: true,
  }).then(confirmed => {
    if (confirmed) {
      controller.discardAll()
      props.onClose?.()
    }
  })
}

const conflictItems = computed(() => state.value.conflicts.map(conflict => {
  const meta = rowMap.value.get(conflict.id) ?? { id: conflict.id }
  const draftForRow = state.value.drafts[conflict.id] ?? {}
  const origRow = state.value.baselines[conflict.id]
  const changedKeys = Object.keys(draftForRow)
  const keys = changedKeys.length > 0 ? changedKeys : columns.value.map(c => c.key)
  return {
    conflict,
    label: labelFor(meta),
    fields: keys.map(key => ({
      key,
      col: colMap.value.get(key)!,
      original: origRow?.values?.[key],
      yours: Object.hasOwn(draftForRow, key) ? draftForRow[key] : origRow?.values?.[key],
      current: conflict.values[key],
    })).filter(item => !!item.col),
  }
}))

const previewEntries = computed(() => {
  const preview = state.value.preview
  if (!preview) return []
  const items: { id: string; key: string; rowLabel: string; col: BatchEditColumn; from: FieldValue; to: FieldValue }[] = []
  for (const row of preview.rows) {
    const meta = rowMap.value.get(row.id) ?? { id: row.id }
    for (const [key, change] of Object.entries(row.changes)) {
      const col = colMap.value.get(key)
      if (!col) continue
      items.push({ id: row.id, key, rowLabel: labelFor(meta), col, from: change.from, to: change.to })
    }
  }
  return items
})
</script>

<template>
  <section v-if="unavailable && (state.hasDraft || onClose)" class="flint-batch-editor" data-batch-editor=""
           data-batch-unavailable="" :aria-label="t('Batch edit')">
    <Alert tone="warning">
      {{ state.hasDraft ? t('Some edited rows are no longer available. Your draft has been kept.') : t('No records found.') }}
      <p v-if="state.write.phase === 'unknown'">{{ t('The save result could not be confirmed. Reload current rows before retrying.') }}</p>
      <template #actions>
        <Button v-if="state.write.phase === 'unknown' && onRefresh" variant="secondary"
                data-batch-reload-unknown="" @click="controller.reloadAfterUnknown()">
          {{ t('Reload current rows') }}
        </Button>
        <Button v-else-if="onRefresh" variant="secondary" :loading="state.checking" :disabled="state.write.busy"
                @click="controller.checkAgain()">
          {{ t('Check again') }}
        </Button>
        <Button v-if="onClose" variant="secondary" :disabled="state.write.busy" @click="handleClose" data-batch-close="">
          {{ t('Close batch edit') }}
        </Button>
        <Button v-else variant="secondary" :disabled="state.write.busy || state.write.phase === 'unknown'"
                @click="handleDiscard" data-batch-discard="">
          {{ t('Discard changes') }}
        </Button>
      </template>
    </Alert>
  </section>
  <section
    v-else-if="descriptor && !unavailable"
    ref="container"
    class="flint-batch-editor"
    data-batch-editor=""
    :data-batch-frozen="state.frozen ? 'true' : undefined"
    :aria-label="t('Batch edit')"
  >
    <div class="flint-batch-toolbar">
      <div class="flint-batch-fill" role="group" :aria-label="t('Fill column')">
        <div class="flint-field">
          <label for="flint-batch-fill-col">{{ t('Column') }}</label>
          <select id="flint-batch-fill-col" :disabled="state.frozen" :value="activeFillCol?.key ?? ''" @change="onFillColumnChange">
            <option v-for="col in columns" :key="col.key" :value="col.key">
              {{ localized(locale.language, col.label, col.labels) }}
            </option>
          </select>
        </div>
        <div v-if="activeFillCol" class="flint-field">
          <label for="flint-batch-fill-val">{{ t('Value') }}</label>
          <label v-if="activeFillCol.kind === 'boolean'" class="flint-filter-toggle">
            <input
              id="flint-batch-fill-val"
              type="checkbox"
              :disabled="state.frozen"
              :checked="Boolean(fillValue)"
              @change="fillValue = ($event.target as HTMLInputElement).checked"
            >
            {{ localized(locale.language, activeFillCol.label, activeFillCol.labels) }}
          </label>
          <select
            v-else-if="activeFillCol.kind === 'select'"
            id="flint-batch-fill-val"
            :disabled="state.frozen"
            :value="fillValue == null ? '' : String(fillValue)"
            @change="fillValue = ($event.target as HTMLSelectElement).value"
          >
            <option v-if="!activeFillCol.required || activeFillCol.nullable" value="">—</option>
            <option v-for="choice in activeFillCol.choices ?? []" :key="choice.value" :value="choice.value">
              {{ localized(locale.language, choice.label, choice.labels) }}
            </option>
          </select>
          <input
            v-else
            id="flint-batch-fill-val"
            :type="activeFillCol.kind === 'date' ? 'date' : 'text'"
            :inputmode="activeFillCol.kind === 'integer' ? 'numeric' : activeFillCol.kind === 'decimal' ? 'decimal' : undefined"
            :disabled="state.frozen"
            :placeholder="currencyInputHint(activeFillCol.currency, locale.language)"
            :value="fillValue == null ? '' : String(fillValue)"
            @input="fillValue = ($event.target as HTMLInputElement).value"
          >
        </div>
        <div v-if="scope.groups.length || group" class="flint-field">
          <label for="flint-batch-group">{{ t('Fill group') }}</label>
          <select id="flint-batch-group" v-model="group" :disabled="state.frozen">
            <option value="">{{ t('All groups') }}</option>
            <option v-for="name in scope.groups" :key="name">{{ name }}</option>
          </select>
        </div>
        <Button variant="secondary" :disabled="state.frozen || !scope.targets.length" data-batch-fill-apply="" @click="applyFill">
          {{ group || selectedIds?.length
            ? t('Apply to selected ({count})', { count: scope.targets.length })
            : t('Apply to all editable ({count})', { count: scope.targets.length }) }}
        </Button>
      </div>

      <div class="flint-batch-summary">
        <Badge tone="info">{{ t('Eligible for fill: {count}', { count: scope.targets.length }) }}</Badge>
        <Badge v-if="scope.skipped" tone="neutral">{{ t('Skipped {count}', { count: scope.skipped }) }}</Badge>
        <template v-if="state.hasDraft">
          <Badge tone="info">{{ t('Edited rows: {count}', { count: state.dirtyRowCount }) }}</Badge>
          <Badge tone="neutral">{{ t('Edited cells: {count}', { count: state.dirtyCellCount }) }}</Badge>
        </template>
        <Button
          variant="primary"
          :loading="state.write.phase === 'previewing'"
          :disabled="!state.hasDraft || state.frozen || state.conflicts.length > 0"
          data-batch-preview=""
          @click="controller.requestPreview()"
        >
          {{ state.write.phase === 'previewing' ? t('Checking changes…') : t('Review changes') }}
        </Button>
        <Button
          variant="secondary"
          :disabled="!state.hasDraft || state.frozen"
          data-batch-discard=""
          @click="handleDiscard"
        >
          {{ t('Discard changes') }}
        </Button>
        <Button v-if="onClose" variant="secondary" :disabled="state.write.busy" data-batch-close="" @click="handleClose">
          {{ t('Close batch edit') }}
        </Button>
      </div>
    </div>

    <Alert v-if="state.write.phase === 'unknown'" tone="danger">
      {{ t('The save result could not be confirmed. Reload current rows before retrying.') }}
      <template #actions>
        <Button v-if="onRefresh" variant="secondary" data-batch-reload-unknown="" @click="controller.reloadAfterUnknown()">
          {{ t('Reload current rows') }}
        </Button>
      </template>
    </Alert>

    <Alert v-if="state.write.phase === 'error' && state.write.message" tone="error">
      {{ t(state.write.message) }}
    </Alert>

    <Alert v-if="state.conflicts.length > 0" tone="warning" :title="t('One or more records changed since they were opened.')">
      <p>{{ t('Resolve conflicts before reviewing changes again.') }}</p>
      <div class="flint-batch-table-wrap">
        <table class="flint-batch-conflict-table" data-batch-conflicts="">
          <thead>
            <tr>
              <th scope="col">{{ t('Row') }}</th>
              <th scope="col">{{ t('Field') }}</th>
              <th scope="col">{{ t('Original') }}</th>
              <th scope="col">{{ t('Your change') }}</th>
              <th scope="col">{{ t('Current') }}</th>
              <th scope="col">{{ t('Actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <template v-for="entry in conflictItems" :key="entry.conflict.id">
              <tr v-for="(field, idx) in entry.fields" :key="entry.conflict.id + ':' + field.key" :data-conflict-row="entry.conflict.id">
                <th v-if="idx === 0" scope="row" :rowspan="entry.fields.length">{{ entry.label }}</th>
                <td>{{ localized(locale.language, field.col.label, field.col.labels) }}</td>
                <td>{{ formatBatchValue(field.col, field.original, locale.language) }}</td>
                <td>{{ formatBatchValue(field.col, field.yours, locale.language) }}</td>
                <td>{{ formatBatchValue(field.col, field.current, locale.language) }}</td>
                <td v-if="idx === 0" :rowspan="entry.fields.length">
                  <div class="flint-batch-conflict-actions">
                    <Button
                      variant="primary"
                      :data-conflict-keep="entry.conflict.id"
                      @click="controller.resolveConflictRow(entry.conflict.id, 'keep')"
                    >
                      {{ t('Keep my value') }}
                    </Button>
                    <Button
                      variant="secondary"
                      :data-conflict-accept="entry.conflict.id"
                      @click="controller.resolveConflictRow(entry.conflict.id, 'accept')"
                    >
                      {{ t('Use current value') }}
                    </Button>
                  </div>
                </td>
              </tr>
            </template>
          </tbody>
        </table>
      </div>
    </Alert>

    <div class="flint-batch-table-wrap">
      <table class="flint-batch-table">
        <thead>
          <tr>
            <th scope="col">{{ t('Row') }}</th>
            <th v-for="col in columns" :key="col.key" scope="col">
              {{ localized(locale.language, col.label, col.labels) }}
              <small v-if="col.currency" class="flint-batch-cell-hint"> ({{ col.currency }})</small>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in rows"
            :key="row.id"
            :data-batch-row="row.id"
            :data-dirty="state.drafts[row.id] ? 'true' : undefined"
            :data-readonly="!descriptor.rows[row.id] ? 'true' : undefined"
          >
            <th scope="row">
              <div>{{ labelFor(row) }}</div>
              <small v-if="row.group">{{ row.group }}</small>
              <Badge v-if="!descriptor.rows[row.id]" tone="neutral">{{ t('Read-only') }}</Badge>
              <p v-if="state.cellErrors[row.id]?._form" class="flint-batch-cell-error" role="alert">
                {{ state.cellErrors[row.id]._form }}
              </p>
            </th>
            <td v-for="col in columns" :key="col.key">
              <template v-if="!descriptor.rows[row.id]">
                {{ formatBatchValue(col, (row.values?.[col.key] ?? null) as FieldValue, locale.language) }}
              </template>
              <div
                v-else
                class="flint-batch-cell"
                :data-batch-cell="row.id + ':' + col.key"
                :data-dirty="controller.isCellDirty(row.id, col.key) ? 'true' : undefined"
                :data-field-invalid="state.cellErrors[row.id]?.[col.key] ? '' : undefined"
              >
                <div class="flint-batch-cell-control">
                  <input
                    v-if="col.kind === 'boolean'"
                    :id="'batch-' + row.id + '-' + col.key"
                    type="checkbox"
                    :aria-label="labelFor(row) + ' — ' + localized(locale.language, col.label, col.labels)"
                    :aria-invalid="state.cellErrors[row.id]?.[col.key] ? 'true' : undefined"
                    :disabled="state.frozen"
                    :checked="Boolean(controller.cellValue(row.id, col.key))"
                    @change="controller.setCell(row.id, col.key, ($event.target as HTMLInputElement).checked)"
                    @keydown="handleCellKeydown($event, row.id, col.key)"
                  >
                  <select
                    v-else-if="col.kind === 'select'"
                    :id="'batch-' + row.id + '-' + col.key"
                    :aria-label="labelFor(row) + ' — ' + localized(locale.language, col.label, col.labels)"
                    :aria-invalid="state.cellErrors[row.id]?.[col.key] ? 'true' : undefined"
                    :disabled="state.frozen"
                    :value="controller.cellValue(row.id, col.key) == null ? '' : String(controller.cellValue(row.id, col.key))"
                    @change="controller.setCell(row.id, col.key, parseCellInput(col, ($event.target as HTMLSelectElement).value))"
                    @keydown="handleCellKeydown($event, row.id, col.key)"
                  >
                    <option v-if="!col.required || col.nullable" value="">—</option>
                    <option v-for="choice in col.choices ?? []" :key="choice.value" :value="choice.value">
                      {{ localized(locale.language, choice.label, choice.labels) }}
                    </option>
                  </select>
                  <input
                    v-else
                    :id="'batch-' + row.id + '-' + col.key"
                    :type="col.kind === 'date' ? 'date' : 'text'"
                    :inputmode="col.kind === 'integer' ? 'numeric' : col.kind === 'decimal' ? 'decimal' : undefined"
                    :aria-label="labelFor(row) + ' — ' + localized(locale.language, col.label, col.labels)"
                    :aria-invalid="state.cellErrors[row.id]?.[col.key] ? 'true' : undefined"
                    :disabled="state.frozen"
                    :value="controller.cellValue(row.id, col.key) == null ? '' : String(controller.cellValue(row.id, col.key))"
                    @input="controller.setCell(row.id, col.key, parseCellInput(col, ($event.target as HTMLInputElement).value))"
                    @keydown="handleCellKeydown($event, row.id, col.key)"
                  >
                  <button
                    v-if="col.nullable && !col.required && controller.cellValue(row.id, col.key) != null && col.kind !== 'boolean'"
                    type="button"
                    class="flint-button flint-button-secondary flint-batch-clear"
                    :disabled="state.frozen"
                    @click="controller.setCell(row.id, col.key, null)"
                  >
                    {{ t('Clear') }}
                  </button>
                </div>
                <p
                  v-if="col.currency && typeof controller.cellValue(row.id, col.key) === 'string' && /^-?\d+$/.test(String(controller.cellValue(row.id, col.key)))"
                  class="flint-batch-cell-hint"
                >
                  {{ display(controller.cellValue(row.id, col.key), locale.language, col.currency) }}
                </p>
                <p v-if="state.cellErrors[row.id]?.[col.key]" class="flint-batch-cell-error" role="alert">
                  {{ state.cellErrors[row.id][col.key] }}
                </p>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <Modal
      :open="state.preview !== null"
      :title="t('Preview changes')"
      size="lg"
      @close="controller.closePreview()"
    >
      <div v-if="state.preview" data-batch-preview-body="">
        <p v-if="(state.preview.unchangedCount ?? 0) > 0" class="flint-batch-preview-meta">
          {{ t('Unchanged rows skipped: {count}.', { count: state.preview.unchangedCount ?? 0 }) }}
        </p>
        <p v-if="previewEntries.length === 0">{{ t('No changes to save.') }}</p>
        <div v-else class="flint-batch-table-wrap">
          <table class="flint-batch-table">
            <thead>
              <tr>
                <th scope="col">{{ t('Row') }}</th>
                <th scope="col">{{ t('Field') }}</th>
                <th scope="col">{{ t('Was') }}</th>
                <th scope="col">{{ t('Will be') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="entry in previewEntries" :key="entry.id + ':' + entry.key" :data-preview-change="entry.id + ':' + entry.key">
                <th scope="row">{{ entry.rowLabel }}</th>
                <td>{{ localized(locale.language, entry.col.label, entry.col.labels) }}</td>
                <td>{{ formatBatchValue(entry.col, entry.from, locale.language) }}</td>
                <td>{{ formatBatchValue(entry.col, entry.to, locale.language) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
      <template #actions>
        <Button
          variant="secondary"
          :disabled="state.write.phase === 'saving'"
          data-batch-preview-back=""
          @click="controller.closePreview()"
        >
          {{ t('Back to editing') }}
        </Button>
        <Button
          variant="primary"
          :loading="state.write.phase === 'saving'"
          :disabled="!state.preview?.confirmation || previewEntries.length === 0 || state.write.busy"
          data-batch-apply=""
          @click="controller.applyPreview()"
        >
          {{ state.write.phase === 'saving' ? t('Saving changes…') : t('Save changes') }}
        </Button>
      </template>
    </Modal>
  </section>
</template>
