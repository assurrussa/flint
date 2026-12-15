<script setup lang="ts">
import { ref, onScopeDispose } from 'vue'
import { panelRequest, type PageProps } from '@assurrussa/flint-vue'
import type { Metrics, Report } from './reports'
import './reports.css'

const props = defineProps<PageProps<Report>>()
const metrics = ref(props.data.metrics)
const period = ref(metrics.value.period)
const failed = ref(false)
let active: AbortController | undefined
onScopeDispose(() => active?.abort())

async function show() {
  active?.abort()
  const request = new AbortController()
  active = request
  failed.value = false
  try {
    const result = await panelRequest<Metrics>(props.data.metricsUrl + '?period=' + period.value, { signal: request.signal })
    if (!result.response.ok) throw new Error()
    if (!request.signal.aborted) metrics.value = result.data
  } catch {
    if (!request.signal.aborted) {
      period.value = metrics.value.period
      failed.value = true
    }
  }
}
</script>

<template>
  <div class="report-dashboard">
    <header class="flint-heading">
      <div><h1>{{ page.title }}</h1><p>{{ data.description }}</p></div>
      <select v-model="period" aria-label="Period" @change="show">
        <option value="week">Last 7 days</option>
        <option value="fortnight">Last 14 days</option>
      </select>
    </header>
    <section class="flint-panel flint-section" :aria-busy="period !== metrics.period">
      <h2>Site visits</h2>
      <strong class="report-total">{{ metrics.total }}</strong>
      <div class="report-chart" role="img" :aria-label="'Daily visits: ' + metrics.daily.join(', ')">
        <span v-for="(visits, i) in metrics.daily" :key="i" :style="{ height: visits / metrics.peak * 100 + '%' }" :title="String(visits)" />
      </div>
      <div class="report-axis"><span>{{ metrics.daily.length }} days ago</span><span>Yesterday</span></div>
      <p v-if="failed" role="alert">Could not refresh visits. Showing the last report.</p>
    </section>
    <section class="flint-panel flint-section">
      <h2>Traffic sources</h2>
      <ul class="report-sources">
        <li v-for="source in metrics.sources" :key="source.name">{{ source.name }}<strong>{{ source.visits }}</strong></li>
      </ul>
    </section>
  </div>
</template>
