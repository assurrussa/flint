<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed, onScopeDispose, shallowRef } from 'vue'

import type { GridNarrowMode } from '../datagrid/contract.ts'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import type { ShellProps } from '../shared/contracts.ts'
import { pageShell } from '../shared/page.ts'
import { gridActions, gridLinks, gridProps, rowControlGroups, type GridState, type StandaloneGrid } from '../shared/standaloneGrid.ts'
import '../shared/list.css'
import '../shared/standaloneGrid.css'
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
const table = computed(() => gridProps(props.grid, locale.value.language, t))
</script>

<template>
  <Shell v-bind="pageShell(props)" :title="table.label">
    <PageHeader :title="table.label">
      <Link v-for="link in gridLinks(grid, t)" :key="link.key" :href="link.url" :class="link.style">
        <Icon v-if="link.icon" :name="link.icon" />{{ link.label }}
      </Link>
    </PageHeader>
    <section class="flint-panel flint-list flint-standalone-grid" :aria-label="table.label">
      <Alert v-if="state.error" :tone="state.saved ? 'warning' : 'error'">
        {{ state.error }}
        <template #actions><Button variant="secondary" @click="actions.refresh">{{ t('Refresh list') }}</Button></template>
      </Alert>
      <DataGrid v-bind="table" :busy="state.busy" :on-navigate="url => router.visit(url)"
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
