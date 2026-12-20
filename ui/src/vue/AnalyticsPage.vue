<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { csrfToken } from '../shared/csrf.ts'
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
const connection = computed(() => props.analytics.connection)
const visit = (event: Event) => router.visit((event.target as HTMLSelectElement).value)
</script>

<template>
  <Shell v-bind="props" :title="view.title">
    <header class="flint-heading flint-analytics-heading">
      <h1>{{ view.title }} <span>{{ analytics.site }}</span></h1>
      <div class="flint-analytics-tools">
        <template v-for="(targets, index) in [view.sites, view.sources]" :key="index">
          <select v-if="targets.length > 1" class="flint-select" :aria-label="t(index ? 'Source' : 'Site')"
            :value="targets.find(p => p.active)?.url" @change="visit">
            <option v-for="target in targets" :key="target.url" :value="target.url">{{ target.label }}</option>
          </select>
        </template>
        <select v-if="!connection" class="flint-select" :aria-label="t('Period')"
          :value="view.periods.find(p => p.days === analytics.days)?.url" @change="visit">
          <option v-for="period in view.periods" :key="period.days" :value="period.url">{{ period.title }}</option>
        </select>
        <Link v-if="analytics.settings" class="flint-button flint-button-secondary" :href="analytics.settings">{{ t('Analytics connections') }}</Link>
      </div>
    </header>
    <section v-if="connection" class="flint-panel flint-section flint-analytics-connection">
      <h2>{{ view.sources.find(p => p.active)?.label }}</h2>
      <p v-if="view.notice" role="status">{{ view.notice }}</p>
      <div>{{ t('Google redirect URI') }}<code>{{ connection.callback }}</code></div>
      <div v-if="connection.property">{{ t('Google property') }}<code>{{ connection.property }}</code></div>
      <div v-if="connection.choose && connection.cancel" class="flint-analytics-tools">
        <form method="post" :action="connection.choose" class="flint-analytics-tools">
          <input type="hidden" name="_token" :value="csrfToken()" />
          <select required name="property" :aria-label="t('Google property')" class="flint-select">
            <option disabled selected value="">{{ t('Choose a property') }}</option>
            <option v-for="option in connection.options" :key="option.value" :value="option.value">{{ option.label }}</option>
          </select>
          <button class="flint-button">{{ t('Use this property') }}</button>
        </form>
        <form method="post" :action="connection.cancel">
          <input type="hidden" name="_token" :value="csrfToken()" />
          <button class="flint-button flint-button-secondary">{{ t('Cancel') }}</button>
        </form>
      </div>
      <div v-else class="flint-analytics-tools">
        <form method="post" :action="connection.start">
          <input type="hidden" name="_token" :value="csrfToken()" />
          <button class="flint-button">{{ t(connection.property ? 'Change connection' : 'Connect Google') }}</button>
        </form>
        <form v-if="connection.disconnect" method="post" :action="connection.disconnect">
          <input type="hidden" name="_token" :value="csrfToken()" />
          <button class="flint-button flint-button-secondary">{{ t('Disconnect') }}</button>
        </form>
      </div>
      <details v-if="connection.revoke"><summary>{{ t('Revoke Google access') }}</summary>
        <p>{{ t('Revoking access may affect other Google connections for this account.') }}</p>
        <form method="post" :action="connection.revoke">
          <input type="hidden" name="_token" :value="csrfToken()" />
          <button class="flint-button flint-button-secondary">{{ t('Revoke Google access') }}</button>
        </form>
      </details>
    </section>
    <div v-else class="flint-analytics">
      <div class="flint-panel flint-analytics-meta">
        <strong v-if="view.sources.length === 1">{{ view.sources[0].label }}</strong>
        <span>{{ view.period }} · {{ analytics.zone }}</span>
        <time v-if="view.synced" :datetime="analytics.synced">{{ view.synced }}</time>
        <span role="status" :data-state="analytics.status">{{ view.status }}</span>
      </div>
      <section v-if="view.search" class="flint-panel flint-section flint-analytics-search">
        <h2>{{ t('Search queries') }}</h2>
        <TableScroll><table :aria-label="t('Search queries')">
          <thead><tr><th scope="col">{{ t('Query') }}</th><th v-for="column in view.search.columns" :key="column" scope="col">{{ column }}</th></tr></thead>
          <tbody><tr v-for="(row, i) in view.search.rows" :key="i">
            <th scope="row">{{ row.label }}</th><td v-for="(value, j) in row.values" :key="j">{{ value }}</td>
          </tr></tbody>
        </table></TableScroll>
      </section>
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
