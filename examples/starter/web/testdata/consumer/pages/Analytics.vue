<script setup lang="ts">
import { computed, ref, onScopeDispose } from 'vue'
import {
  Alert, IconButton, PageHeader, Panel, Select, Tooltip, panelRequest, type PageProps,
} from '@assurrussa/flint-vue'
import { dailyVisits, type Metrics, type Report } from './reports'
import './reports.css'

const props = defineProps<PageProps<Report>>()
const metrics = ref(props.data.metrics)
const period = ref(metrics.value.period)
const failed = ref(false)
const pending = ref(false)
const day = ref(0)
const days = computed(() => dailyVisits(metrics.value))
let active: AbortController | undefined
onScopeDispose(() => active?.abort())

async function show() {
  active?.abort()
  const request = new AbortController()
  active = request
  failed.value = false
  pending.value = true
  try {
    const result = await panelRequest<Metrics>(props.data.metricsUrl + '?period=' + period.value, { signal: request.signal })
    if (!result.response.ok) throw new Error()
    if (!request.signal.aborted) {
      if (period.value !== metrics.value.period || day.value >= result.data.daily.length) day.value = 0
      metrics.value = result.data
    }
  } catch {
    if (!request.signal.aborted) {
      period.value = metrics.value.period
      failed.value = true
    }
  } finally {
    if (!request.signal.aborted) pending.value = false
  }
}
</script>

<template>
  <div class="report-dashboard">
    <PageHeader :title="page.title" :hint="data.description">
      <div class="report-controls">
        <Tooltip v-slot="{ id }" text="Reload the selected period">
          <IconButton icon="refresh" label="Refresh report" :aria-describedby="id" :disabled="pending" @click="show" />
        </Tooltip>
        <Select v-model="period" aria-label="Period" @change="show">
          <option value="week">Last 7 days</option>
          <option value="fortnight">Last 14 days</option>
        </Select>
      </div>
    </PageHeader>
    <Panel title="Site visits">
      <div :aria-busy="pending">
        <strong class="report-total" aria-live="polite">{{ metrics.total }}</strong>
        <template v-if="days.length">
          <output class="report-day">{{ days[day]?.label }}</output>
          <div class="report-chart" role="radiogroup" aria-label="Daily visits" :key="metrics.period">
            <label v-for="(item, index) in days" :key="index">
              <input type="radio" name="daily-visits" :aria-label="item.label" v-model="day" :value="index" />
              <span :style="{ height: item.height }" />
              <small aria-hidden="true">{{ item.tick }}</small>
            </label>
          </div>
        </template>
        <Alert v-else tone="info">No visits for this period.</Alert>
      </div>
      <Alert v-if="failed">Could not refresh visits. Showing the last report.</Alert>
    </Panel>
    <Panel title="Traffic sources">
      <ul v-if="metrics.sources.length" class="report-sources">
        <li v-for="source in metrics.sources" :key="source.name">{{ source.name }}<strong>{{ source.visits }}</strong></li>
      </ul>
      <Alert v-else tone="info">No traffic sources.</Alert>
    </Panel>
  </div>
</template>
