<script setup lang="ts" generic="Row extends GridRow">
import { computed } from 'vue'
import { nextSort, type GridColumn, type GridProps, type GridRow, type GridVisit } from '../contract.ts'
import '../grid.css'
import Pager from './Pager.vue'
import GridImage from './GridImage.vue'

const props = defineProps<GridProps<Row>>()
const slots = defineSlots<{
  cell?: (slot: { row: Row, column: GridColumn }) => unknown
  actions?: (slot: { row: Row }) => unknown
}>()
const actions = computed(() => !!slots.actions || (!!props.onAction && props.rows.some(row => row.actions?.length)))
function visitPage(visit: GridVisit) {
  if (props.onVisit) props.onVisit(visit)
  else if (visit.page !== undefined) props.onPage?.(visit.page)
}
</script>

<template>
  <div class="datagrid-scroll" :aria-busy="busy ?? false">
    <table v-if="rows.length" class="datagrid-table" :aria-label="label">
      <thead>
        <tr>
          <th v-for="column in columns" :key="column.key" scope="col" :aria-sort="sort?.key === column.key ? sort.direction : undefined">
            <button v-if="column.sortable && onSort" class="datagrid-sort" type="button" :disabled="busy"
                    @click="onSort?.(nextSort(column.key, sort))">{{ column.label }}<span class="datagrid-sort-indicator" aria-hidden="true" /></button>
            <template v-else>{{ column.label }}</template>
          </th>
          <th v-if="actions" scope="col" class="datagrid-actions">{{ actionsLabel ?? 'Actions' }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in rows" :key="row.id">
          <td v-for="column in columns" :key="column.key">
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
  <Pager v-if="pagination && (onVisit || onPage)" :page="pagination" :options="paginationOptions" :navigation="navigation"
    :busy="busy" :label="paginationLabel" :previous-label="previousLabel" :next-label="nextLabel" :size-label="sizeLabel"
    :more-label="moreLabel" :restart-label="restartLabel" :on-visit="visitPage" />
</template>
