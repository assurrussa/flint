<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed, onMounted, onScopeDispose, shallowRef, toRaw } from 'vue'

import type { GridNarrowMode } from '../datagrid/contract.ts'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import type { ShellProps } from '../shared/contracts.ts'
import { pageShell } from '../shared/page.ts'
import { gridActions, gridControls, gridLinks, gridProps, rowControlGroups, visitGrid, type GridState, type StandaloneGrid } from '../shared/standaloneGrid.ts'
import { restoreToolbarFocus, type ToolbarControl } from '../shared/toolbarFocus.ts'
import '../shared/list.css'
import '../shared/standaloneGrid.css'
import ActiveFilters from './ActiveFilters.vue'
import ListFilters from './ListFilters.vue'
import ListFiltersButton from './ListFiltersButton.vue'
import ListSearch from './ListSearch.vue'
import Alert from './Alert.vue'
import Button from './Button.vue'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import PageHeader from './PageHeader.vue'
import RowActions from './RowActions.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { grid: StandaloneGrid }>()
const { locale, t } = useLocale()
const mode = shallowRef<GridNarrowMode>('summary')
const state = shallowRef<GridState>({ busy: false })
const actions = gridActions(router, next => { state.value = next })
onScopeDispose(actions.dispose)
const filtersOpen = shallowRef(false)
const controls = computed(() => gridControls(props.grid, t))

onMounted(() => restoreToolbarFocus(toRaw(props.grid)))

function navigate(url: string, control?: ToolbarControl, index?: number) {
  if (!state.value.busy) visitGrid(router, url, control, index)
}

function reset() {
  navigate(controls.value.filterURL(), 'filters')
}

function apply(event: Event) {
  if (event.currentTarget instanceof HTMLFormElement) navigate(controls.value.filterURL(new FormData(event.currentTarget)))
}

const table = computed(() => gridProps(props.grid, locale.value.language, t))
</script>

<template>
  <Shell v-bind="pageShell(props)" :title="table.label">
    <PageHeader :tooltip="grid.tooltip && t(grid.tooltip)" :title="table.label" :hint="grid.description && t(grid.description)">
      <Link v-for="link in gridLinks(grid, t)" :key="link.key" :data-flint-tooltip="link.tooltip && t(link.tooltip)" :href="link.url" :class="link.style">
        <Icon v-if="link.icon" :name="link.icon" />{{ link.label }}
      </Link>
    </PageHeader>
    <section class="flint-panel flint-list flint-standalone-grid" :aria-label="table.label">
      <Alert v-if="state.error" :tone="state.saved ? 'warning' : 'error'">
        {{ state.error }}
        <template #actions><Button variant="secondary" @click="actions.refresh">{{ t('Refresh list') }}</Button></template>
      </Alert>
      <div v-if="grid.searchable || controls.fields.length" class="flint-list-toolbar">
        <ListSearch v-if="grid.searchable" :key="controls.search" :label="t('Search')" :value="controls.search"
                    :busy="state.busy" @search="term => navigate(controls.searchURL(term), term.trim() ? undefined : 'search')" />
        <ListFiltersButton v-if="controls.fields.length" :open="filtersOpen" :count="controls.applied.length"
                           @toggle="filtersOpen = !filtersOpen" />
        <button v-if="!state.error" class="flint-button flint-button-secondary flint-list-tool" type="button" :disabled="state.busy"
                :aria-label="t('Refresh')" :title="t('Refresh')" @click="actions.refresh">
          <Icon name="refresh" /><span>{{ t('Refresh') }}</span>
        </button>
      </div>
      <ActiveFilters v-if="controls.applied.length" :active-filters="controls.applied" :busy="state.busy"
                     :filters-open="filtersOpen" @reset="reset" @remove="(key, index) => navigate(controls.removeURL(key), 'filters', index)" />
      <ListFilters v-if="controls.fields.length" :fields="controls.fields" :filters="controls.values"
                   :count="controls.applied.length" :open="filtersOpen" :busy="state.busy" @reset="reset" @apply="apply" />
      <DataGrid v-bind="table" :busy="state.busy" :on-navigate="navigate" :on-sort="sort => navigate(controls.sortURL(sort))"
                :narrow-mode="mode" :on-narrow-mode-change="next => mode = next">
        <template v-if="table.rows.some(row => row.actions?.length)" #actions="{ row }">
          <div class="flint-list-actions">
            <RowActions v-for="{ overflow, controls } in rowControlGroups(row, t)" :key="String(overflow)"
                        :inline="!overflow" :label="t('Row actions')">
              <component v-for="{ action, icon, label, style, attrs } in controls" :key="action.key"
                         :is="action.method ? 'button' : Link" :class="style" v-bind="attrs"
                         :href="action.method ? undefined : action.url" :type="action.method ? 'button' : undefined"
                         :disabled="action.method ? state.busy || !!state.error : undefined"
                         @click="action.method && actions.run(action, $event.currentTarget)">
                <Icon v-if="icon" :name="icon" />
                <template v-if="overflow">{{ label }}</template>
              </component>
            </RowActions>
          </div>
        </template>
      </DataGrid>
    </section>
  </Shell>
</template>
