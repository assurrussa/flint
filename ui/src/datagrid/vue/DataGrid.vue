<script setup lang="ts" generic="Row extends GridRow">
import { computed, ref, watch } from 'vue'
import { type GridViewport, changeColumn, gridHeaders, gridSummary, observeNarrow, maxWidth, minWidth, normalizeGridLayout, observePins, resizeWithKeys, resizeWithPointer } from '../layout.ts'
import { nextSort, type GridColumn, type GridNarrowMode, type GridProps, type GridRow } from '../contract.ts'
import { cellTooltip, observeTooltips } from '../tooltips.ts'
import '../grid.css'
import Pager from './Pager.vue'
import GridImage from './GridImage.vue'

const props = defineProps<GridProps<Row>>()
const slots = defineSlots<{
  leadingHeader?: () => unknown
  leadingCell?: (slot: { row: Row }) => unknown
  cell?: (slot: { row: Row, column: GridColumn }) => unknown
  actions?: (slot: { row: Row }) => unknown
}>()
const actions = computed(() => !!slots.actions || (!!props.onAction && props.rows.some(row => row.actions?.length)))
const scroll = ref<HTMLDivElement>()
const current = computed(() => normalizeGridLayout(props.columns, props.layout))
const headers = computed(() => gridHeaders(props.columns, current.value))
const pinKey = computed(() => JSON.stringify(headers.value.map(head => [head.column.key, head.pin, head.width])))
const t = (message: string) => props.translate?.(message) ?? message
const hasSummaries = computed(() => Boolean(props.summaries && headers.value.some(({ column }) => (props.summaries?.[column.key]?.length ?? 0) > 0)))
const summaryTotals = computed(() => headers.value.flatMap(({ column }) => (props.summaries?.[column.key] ?? []).map((item, idx) => ({
  key: `${column.key}-${item.kind}-${idx}`,
  label: `${column.label} · ${t(item.label || item.kind)}`,
  value: item.value,
}))))
const viewport = ref<GridViewport>({ narrow: false })
const local = ref<GridNarrowMode>('table')
const summary = computed(() => gridSummary(headers.value, props.summaryFields, props.sort))
const enabled = computed(() => summary.value.primary.length > 0)
const compact = computed(() => enabled.value && (viewport.value.editing
  ? viewport.value.editing === 'summary'
  : viewport.value.narrow && (props.narrowMode ?? local.value) === 'summary'))
watch(scroll, (element, _, cleanup) => {
  if (element) cleanup(observeTooltips(element.ownerDocument))
}, { flush: 'post' })
watch([scroll, enabled], ([element, active], _, cleanup) => {
  if (element && active) cleanup(observeNarrow(element, value => { viewport.value = value }))
}, { flush: 'post' })
function changeMode(mode: GridNarrowMode) {
  if (props.narrowMode === undefined) local.value = mode
  props.onNarrowModeChange?.(mode)
}
function changeSort(event: Event) {
  const { key, direction } = summary.value.sorts[Number((event.target as HTMLSelectElement).value)]
  props.onSort?.({ key, direction })
}
watch([scroll, () => props.rows.length > 0 && !compact.value, pinKey, actions, () => props.busy, () => !!props.onLayoutChange], ([element, populated], _, cleanup) => {
  if (element && populated) {
    const stop = observePins(element)
    if (stop) cleanup(stop)
  }
}, { flush: 'post' })
function resize(key: string) {
  return (width?: number) => props.onLayoutChange?.(changeColumn(current.value, key, { width }))
}
</script>

<template>
  <div v-if="enabled && (viewport.narrow || compact)" class="datagrid-mode" role="group" :aria-label="t('Record layout')">
    <button type="button" :disabled="busy || !!viewport.editing" :aria-pressed="!compact" @click="changeMode('table')">{{ t('Table') }}</button>
    <button type="button" :disabled="busy || !!viewport.editing" :aria-pressed="compact" @click="changeMode('summary')">{{ t('Summary') }}</button>
    <span v-if="viewport.editing" role="status">{{ t('Save or cancel cell edits before changing views.') }}</span>
    <select v-if="compact && onSort && summary.sorts.length" :aria-label="t('Sort records')" :disabled="busy || !!viewport.editing"
            :value="summary.selected" @change="changeSort">
      <option :value="-1" disabled>{{ t('Sort records') }}</option>
      <option v-for="(option, i) in summary.sorts" :key="i" :value="i">{{ option.label }}</option>
    </select>
  </div>
  <div ref="scroll" class="datagrid-scroll" :aria-busy="busy ?? false"
       :data-density="current.density" :data-sticky-header="current.stickyHeader || undefined">
    <template v-if="compact && rows.length">
      <div v-if="slots.leadingCell && slots.leadingHeader" class="datagrid-summary-leading"><slot name="leadingHeader" /></div>
      <ul class="datagrid-summary" :aria-label="label">
        <li v-for="row in rows" :key="row.id" :data-trashed="row.trashed ? 'true' : undefined">
          <div v-if="slots.leadingCell" class="datagrid-summary-leading"><slot name="leadingCell" :row="row" /></div>
          <template v-for="(fields, index) in [summary.primary, summary.details]" :key="index">
            <component v-if="fields.length" :is="index ? 'details' : 'div'">
              <summary v-if="index">{{ t('Show details') }}</summary>
              <dl>
                <div v-for="column in fields" :key="column.key" :data-grid-column="column.key">
                  <dt>{{ column.label }}</dt>
                  <dd :tabindex="cellTooltip(row, column) ? 0 : undefined" :data-flint-tooltip="cellTooltip(row, column)">
                    <slot name="cell" :row="row" :column="column">
                      <GridImage v-if="column.image" :value="row.values[column.key]" :display="column.image" :alt="column.imageAlt ?? column.label" />
                      <template v-else>{{ String(row.values[column.key] ?? '') }}</template>
                    </slot>
                  </dd>
                </div>
              </dl>
            </component>
          </template>
          <div v-if="actions" class="datagrid-summary-actions">
            <slot name="actions" :row="row">
              <div class="datagrid-action-list">
                <button v-for="action in row.actions" :key="action.key" type="button" :disabled="busy"
                        :data-flint-tooltip="action.tooltip" @click="onAction?.(row, action)">{{ action.label }}</button>
              </div>
            </slot>
          </div>
        </li>
      </ul>
      <section v-if="hasSummaries" class="datagrid-summary-totals" :aria-label="t('Summaries')">
        <strong>{{ t('Summaries') }}</strong>
        <dl>
          <div v-for="entry in summaryTotals" :key="entry.key">
            <dt>{{ entry.label }}</dt>
            <dd>{{ entry.value }}</dd>
          </div>
        </dl>
      </section>
    </template>
    <table v-else-if="rows.length" class="datagrid-table" :aria-label="label">
      <thead>
        <tr>
          <th v-if="slots.leadingCell" scope="col" class="datagrid-leading"><slot name="leadingHeader" /></th>
          <th v-for="{ column, pin, width, header } in headers" :key="column.key" scope="col" :data-flint-tooltip="column.tooltip"
              :tabindex="column.tooltip && !(column.sortable && onSort) ? 0 : undefined" :aria-label="onLayoutChange ? column.label : undefined"
              :data-grid-column="column.key" :data-grid-pin="pin" :style="header" :aria-sort="sort?.key === column.key ? sort.direction : undefined">
            <button v-if="column.sortable && onSort" class="datagrid-sort" type="button" :disabled="busy"
                    @click="onSort?.(nextSort(column.key, sort))">{{ column.label }}<span class="datagrid-sort-indicator" aria-hidden="true" /></button>
            <template v-else>{{ column.label }}</template>
            <span v-if="onLayoutChange && !busy" class="datagrid-resize" tabindex="0" role="separator" aria-orientation="vertical"
                  :aria-label="resizeLabel?.(column) ?? 'Resize ' + column.label"
                  :aria-valuemin="minWidth" :aria-valuemax="maxWidth" :aria-valuenow="width"
                  @pointerdown="resizeWithPointer($event, $event.currentTarget as HTMLElement, resize(column.key))"
                  @keydown="resizeWithKeys($event, $event.currentTarget as HTMLElement, resize(column.key))"
                  @dblclick="resize(column.key)()" />
          </th>
          <th v-if="actions" scope="col" class="datagrid-actions">{{ actionsLabel ?? 'Actions' }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.id" :data-trashed="row.trashed ? 'true' : undefined">
          <td v-if="slots.leadingCell" class="datagrid-leading"><slot name="leadingCell" :row="row" /></td>
          <td v-for="{ column, pin, position } in headers" :key="column.key" :data-grid-column="column.key"
              :tabindex="cellTooltip(row, column) ? 0 : undefined" :data-flint-tooltip="cellTooltip(row, column)"
              :data-grid-pin="pin" :style="position">
            <slot name="cell" :row="row" :column="column">
              <GridImage v-if="column.image" :value="row.values[column.key]" :display="column.image" :alt="column.imageAlt ?? column.label" />
              <template v-else>{{ String(row.values[column.key] ?? '') }}</template>
            </slot>
          </td>
          <td v-if="actions" class="datagrid-actions">
            <slot name="actions" :row="row">
              <div class="datagrid-action-list">
                <button v-for="action in row.actions" :key="action.key" type="button" :disabled="busy"
                        :data-flint-tooltip="action.tooltip" @click="onAction?.(row, action)">{{ action.label }}</button>
              </div>
            </slot>
          </td>
        </tr>
      </tbody>
      <tfoot v-if="hasSummaries">
        <tr>
          <td v-if="slots.leadingCell" class="datagrid-leading" />
          <td v-for="{ column, pin, position } in headers" :key="column.key" :data-grid-column="column.key"
              :data-grid-pin="pin" :style="position">
            <div v-if="summaries?.[column.key]?.length" class="datagrid-summary-cell">
              <div v-for="(item, idx) in summaries[column.key]" :key="`${item.kind}-${idx}`" class="datagrid-summary-item">
                <span class="datagrid-summary-label">{{ t(item.label || item.kind) }}</span>
                <span class="datagrid-summary-value">{{ item.value }}</span>
              </div>
            </div>
          </td>
          <td v-if="actions" class="datagrid-actions" />
        </tr>
      </tfoot>
    </table>
    <p v-else class="datagrid-empty" role="status">{{ emptyLabel }}</p>
  </div>
  <Pager v-if="pager" :pager="pager" :page-size="pager.pageSize ?? pagination?.pageSize ?? 0" :busy="busy"
    :label="paginationLabel" :previous-label="previousLabel" :next-label="nextLabel" :size-label="sizeLabel"
    :restart-label="restartLabel" :on-navigate="onNavigate" />
  <nav v-else-if="pagination && onPage" class="datagrid-pagination" :aria-label="paginationLabel ?? 'Pagination'">
    <button type="button" :disabled="busy || pagination.page <= 1" @click="onPage?.(pagination.page - 1)">
      {{ previousLabel ?? 'Previous' }}
    </button>
    <button type="button" :disabled="busy || pagination.page * pagination.pageSize >= pagination.total"
      @click="onPage?.(pagination.page + 1)">{{ nextLabel ?? 'Next' }}</button>
  </nav>
</template>
