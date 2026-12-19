<script setup lang="ts">
import TableScroll from './TableScroll.vue'
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'
import type { ShellProps } from '../shared/contracts.ts'
import { cellLabel, type MonitorScreen } from '../shared/monitor.ts'
import { useLocale } from './locale.ts'
import MonitorCell from './MonitorCell.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { monitor: MonitorScreen }>()
const { t } = useLocale()
const title = computed(() => cellLabel(props.monitor.title, t))
const tables = computed(() => [
  ...(props.monitor.snapshots ? [{ table: props.monitor.snapshots, id: 'flint-monitor-snapshots' }] : []),
  { table: props.monitor, id: 'flint-monitor-description' },
])
</script>

<template>
  <Shell v-bind="props" :title="title">
    <header class="flint-heading flint-monitor-heading">
      <h1>{{ title }}</h1>
      <div v-if="monitor.links?.length" class="flint-monitor-links">
        <Link v-for="link in monitor.links" :key="link.url" :href="link.url!" class="flint-button flint-button-secondary">{{ cellLabel(link, t) }}</Link>
      </div>
    </header>
    <ul v-if="monitor.highlights?.length" class="flint-monitor-highlights">
      <li v-for="(cell, i) in monitor.highlights" :key="i"><MonitorCell :cell="cell" /></li>
    </ul>
    <section v-for="{table, id} in tables" :key="id" class="flint-panel flint-section flint-monitor" :aria-labelledby="id">
      <h2 :id="id">{{ t(table.description) }}</h2>
      <TableScroll v-if="table.rows.length">
        <table class="flint-table">
          <thead><tr><th v-for="column in table.columns" :key="column" scope="col" :data-actions="column === 'Actions' || undefined">{{ t(column) }}</th></tr></thead>
          <tbody>
            <tr v-for="(row, i) in table.rows" :key="i">
              <td v-for="(cell, j) in row" :key="j" :data-actions="table.columns[j] === 'Actions' || undefined"><MonitorCell :cell="cell" /></td>
            </tr>
          </tbody>
        </table>
      </TableScroll>
      <p v-else>{{ table.empty && t(table.empty) }}</p>
    </section>
  </Shell>
</template>
