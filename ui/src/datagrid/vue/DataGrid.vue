<script setup lang="ts" generic="Row extends GridRow">
import { computed, ref, watch } from 'vue'
import { changeColumn, gridHeaders, maxWidth, minWidth, normalizeGridLayout, observePins, resizeWithKeys, resizeWithPointer } from '../layout.ts'
import { nextSort, type GridColumn, type GridProps, type GridRow } from '../contract.ts'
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
const pinKey = computed(() => JSON.stringify(headers.value.map(head => [head.column.key, head.pin])))
watch([scroll, () => props.rows.length > 0, pinKey, actions], ([element, populated], _, cleanup) => {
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
  <div ref="scroll" class="datagrid-scroll" :aria-busy="busy ?? false"
       :data-density="current.density" :data-sticky-header="current.stickyHeader || undefined">
    <table v-if="rows.length" class="datagrid-table" :aria-label="label">
      <thead>
        <tr>
          <th v-if="slots.leadingCell" scope="col" class="datagrid-leading"><slot name="leadingHeader" /></th>
          <th v-for="{ column, pin, width, header } in headers" :key="column.key" scope="col" :aria-label="onLayoutChange ? column.label : undefined"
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
        <tr v-for="row in rows" :key="row.id">
          <td v-if="slots.leadingCell" class="datagrid-leading"><slot name="leadingCell" :row="row" /></td>
          <td v-for="{ column, pin, position } in headers" :key="column.key" :data-grid-column="column.key"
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
                        @click="onAction?.(row, action)">{{ action.label }}</button>
              </div>
            </slot>
          </td>
        </tr>
      </tbody>
    </table>
    <p v-else class="datagrid-empty" role="status">{{ emptyLabel }}</p>
  </div>
  <Pager v-if="pager" :pager="pager" :page-size="pagination?.pageSize ?? 0" :busy="busy"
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
