<script setup lang="ts">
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
    <section class="flint-panel flint-section flint-monitor" aria-labelledby="flint-monitor-description">
      <h2 id="flint-monitor-description">{{ t(monitor.description) }}</h2>
      <div v-if="monitor.rows.length" class="flint-table-wrap">
        <table class="flint-table">
          <thead><tr><th v-for="column in monitor.columns" :key="column" scope="col">{{ t(column) }}</th></tr></thead>
          <tbody>
            <tr v-for="(row, i) in monitor.rows" :key="i">
              <td v-for="(cell, j) in row" :key="j"><MonitorCell :cell="cell" /></td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else>{{ monitor.empty && t(monitor.empty) }}</p>
    </section>
  </Shell>
</template>
