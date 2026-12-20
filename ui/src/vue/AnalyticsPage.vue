<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { computed } from 'vue'
import { analyticsView, type AnalyticsScreen } from '../shared/analytics.ts'
import '../shared/analytics.css'
import type { ShellProps } from '../shared/contracts.ts'
import TableScroll from './TableScroll.vue'
import Shell from './Shell.vue'
import { useLocale } from './locale.ts'

const props = defineProps<ShellProps & { analytics: AnalyticsScreen }>()
const { locale, t } = useLocale()
const view = computed(() => analyticsView(props.analytics, locale.value.language, t))
</script>

<template>
  <Shell v-bind="props" :title="view.title">
    <header class="flint-heading flint-analytics-heading">
      <h1>{{ view.title }} <span>{{ analytics.site }}</span></h1>
      <select class="flint-select" :aria-label="t('Period')"
        :value="view.periods.find(p => p.days === analytics.days)?.url"
        @change="router.visit(($event.target as HTMLSelectElement).value)">
        <option v-for="period in view.periods" :key="period.days" :value="period.url">{{ period.title }}</option>
      </select>
    </header>
    <div class="flint-analytics">
      <div class="flint-panel flint-analytics-meta">
        <span>{{ view.period }} · {{ analytics.zone }}</span>
        <time v-if="view.synced" :datetime="analytics.synced">{{ view.synced }}</time>
        <span role="status" :data-state="analytics.status">{{ view.status }}</span>
      </div>
      <section v-for="trend in view.trends" :key="trend.label" class="flint-panel flint-section" :aria-label="trend.label">
        <h2>{{ trend.label }}</h2>
        <strong class="flint-analytics-total">{{ trend.total }}</strong>
        <TableScroll><ol class="flint-analytics-trend">
          <li v-for="point in trend.points" :key="point.date">
            <span>{{ point.value }}</span>
            <div aria-hidden="true"><i :style="{ height: point.height }" /></div>
            <span>{{ point.date }}</span>
          </li>
        </ol></TableScroll>
      </section>
      <section v-for="group in view.groups" :key="group.title" class="flint-panel flint-section">
        <h2>{{ group.title }}</h2>
        <table v-if="group.rows.length" :aria-label="group.title">
          <thead><tr><th scope="col">{{ t('Name') }}</th><th scope="col">{{ group.metric }}</th></tr></thead>
          <tbody><tr v-for="row in group.rows" :key="row.label"><th scope="row">{{ row.label }}</th><td>{{ row.value }}</td></tr></tbody>
        </table>
        <p v-else>{{ t('No data') }}</p>
      </section>
    </div>
  </Shell>
</template>
