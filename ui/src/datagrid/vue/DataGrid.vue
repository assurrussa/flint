<script setup lang="ts" generic="Row extends GridRow">
import { computed } from 'vue'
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
</script>

<template>
  <div class="datagrid-scroll" :aria-busy="busy ?? false">
    <table v-if="rows.length" class="datagrid-table" :aria-label="label">
      <thead>
        <tr>
          <th v-if="slots.leadingCell" scope="col" class="datagrid-leading"><slot name="leadingHeader" /></th>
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
          <td v-if="slots.leadingCell" class="datagrid-leading"><slot name="leadingCell" :row="row" /></td>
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
