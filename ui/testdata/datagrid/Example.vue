<script setup lang="ts">
import { computed, ref } from 'vue'
import DataGrid from '../../src/datagrid/vue/DataGrid.vue'
import GridLayoutEditor from '../../src/datagrid/vue/GridLayoutEditor.vue'
import type { GridLayout, GridSort } from '../../src/datagrid/contract.ts'
import { columns, rows } from './data.ts'

const search = ref('')
const layout = ref<GridLayout>({})
const sort = ref<GridSort>()
const page = ref(1)
const action = ref('')
const matched = computed(() => rows.filter(row => row.values.name === search.value || !search.value))
const ordered = computed(() => sort.value?.direction === 'ascending' ? [...matched.value].reverse() : matched.value)
</script>

<template>
  <label>Search <input v-model="search" @input="page = 1"></label>
  <GridLayoutEditor :columns="columns" :layout="layout" :on-layout-change="value => layout = value" />
  <DataGrid :summary-fields="['name', 'team']" :columns="columns" :layout="layout" :on-layout-change="value => layout = value" :rows="ordered.slice(page - 1, page)"
    label="Directory example" empty-label="No matches" :sort="sort" :on-sort="value => sort = value"
    :pagination="{ page, pageSize: 1, total: matched.length }" :on-page="value => page = value"
    :on-action="(row, selected) => action = selected.key + ':' + row.id" />
  <output>{{ action }}</output>
</template>
