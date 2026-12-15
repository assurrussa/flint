<script setup lang="ts">
import { panelURL } from '../shared/panelPath.ts'
import { Link } from '@inertiajs/vue3'

import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import Icon from './Icon.vue'
import DashboardWidgets from './DashboardWidgets.vue'
import { dashboardKey, type Widget } from '../shared/dashboard.ts'
import Shell from './Shell.vue'
import ShellSlots from './ShellSlots.vue'

const props = defineProps<ShellProps & {
  appearanceSettingsUrl?: string
  resources?: NavigationLink[]
  dashboardWidgets?: Widget[]
}>()
const { locale, t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t('Dashboard')" :active="panelURL()">
    <div class="flint-dashboard-overview">
      <header class="flint-heading">
        <h1>{{ t('Dashboard') }}</h1>
        <Link v-if="appearanceSettingsUrl" class="flint-button flint-button-secondary"
              :href="appearanceSettingsUrl"><Icon name="settings" /><span>{{ t('Appearance settings') }}</span></Link>
      </header>
      <ShellSlots :entries="props.slots?.['dashboard.before']" :props="props" />
      <DashboardWidgets v-if="dashboardWidgets?.length" :key="dashboardKey(props, dashboardWidgets)" :widgets="dashboardWidgets" :shell="props" />
    </div>
    <section class="flint-panel flint-section" aria-labelledby="resources-heading">
      <h2 id="resources-heading">{{ t('Resources') }}</h2>
      <ul v-if="resources?.length" class="flint-dashboard-list">
        <li v-for="resource in resources" :key="resource.url">
          <Link :href="resource.url">{{ localized(locale.language, resource.title, resource.titles) }}<span aria-hidden="true">→</span></Link>
        </li>
      </ul>
      <p v-else>{{ t('No resources are available.') }}</p>
    </section>
    <ShellSlots :entries="props.slots?.['dashboard.after']" :props="props" />
  </Shell>
</template>
