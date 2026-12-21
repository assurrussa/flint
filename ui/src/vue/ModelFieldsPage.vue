<script setup lang="ts">
import { router, usePage } from '@inertiajs/vue3'
import { computed } from 'vue'
import type { ShellProps } from '../shared/contracts.ts'
import { modelFieldsView, type ModelFieldsScreen } from '../shared/modelFields.ts'
import '../shared/modelFields.css'
import Shell from './Shell.vue'
import TableScroll from './TableScroll.vue'
import { useLocale } from './locale.ts'

const props = defineProps<ShellProps>()
const { t } = useLocale()
const page = usePage()
const view = computed(() => modelFieldsView(page.flash?.flintModelFields as ModelFieldsScreen | undefined, t))
const visit = (event: Event) => router.visit((event.target as HTMLSelectElement).value)
const reload = () => window.location.reload()
</script>

<template>
  <Shell v-bind="props" :title="t('Model fields')">
    <section v-if="view" class="flint-field-map" data-flint-diagnostic>
      <header class="flint-heading">
        <h1>{{ t('Model fields') }}</h1>
        <select :aria-label="t('Resource')" class="flint-select" :value="view.url" @change="visit">
          <option v-for="c in view.choices" :key="c.key" :value="c.url">{{ c.key }}</option>
        </select>
      </header>
      <div class="flint-panel">
        <div class="flint-field-map-meta">
          <strong>{{ view.model }}</strong><span>{{ view.checked }}</span>
          <b v-if="view.missing">{{ view.missing }}</b><b v-if="view.unknown">{{ view.unknown }}</b>
        </div>
        <TableScroll>
          <table class="flint-table" :aria-label="t('Field map')">
            <thead><tr><th v-for="c in view.columns" :key="c" scope="col">{{ c }}</th></tr></thead>
            <tbody>
              <tr v-for="(row, index) in view.rows" :key="index">
                <td :data-label="view.columns[0]"><div><code>{{ row.key }}</code><small v-if="row.kind">{{ row.kind }}</small></div></td>
                <td :data-label="view.columns[1]"><div><code>{{ row.name }}</code><small>{{ row.type }}</small></div></td>
                <td :data-label="view.columns[2]"><div><code>{{ row.column }}</code><small v-if="row.table">{{ row.table }}</small></div></td>
                <td :data-label="view.columns[3]"><div>{{ row.relation || '—' }}<small v-if="row.target">{{ row.target }}</small></div></td>
                <td :data-label="view.columns[4]"><div><span :data-state="row.status">{{ row.label }}</span></div></td>
              </tr>
            </tbody>
          </table>
        </TableScroll>
      </div>
    </section>
    <section v-else class="flint-panel flint-section">
      <h1>{{ t('Model fields') }}</h1><p>{{ t('Reload to check access and refresh this field map.') }}</p>
      <button type="button" class="flint-button" @click="reload">{{ t('Reload') }}</button>
    </section>
  </Shell>
</template>
