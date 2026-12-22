<script setup lang="ts">
import { panelURL } from '../shared/panelPath.ts'
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'

import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import { sidebarLink } from '../shared/navigation.ts'
import { useLocale } from './locale.ts'
import Icon from './Icon.vue'
import DashboardWidgets from './DashboardWidgets.vue'
import { dashboardEmpty, dashboardKey, type Widget } from '../shared/dashboard.ts'
import Shell from './Shell.vue'
import ShellSlots from './ShellSlots.vue'

const props = defineProps<ShellProps & {
  appearanceSettingsUrl?: string
  resources?: NavigationLink[]
  dashboardWidgets?: Widget[]
}>()
const { locale, t } = useLocale()
const links = computed(() => (props.resources ?? []).map(resource => sidebarLink(resource, locale.value.language, props.navigationBadges)))
</script>

<template>
  <Shell v-bind="props" :title="t('Dashboard')" :active="panelURL()">
    <div class="flint-dashboard-overview">
      <header class="flint-heading">
        <h1>{{ t('Dashboard') }}</h1>
        <Link v-if="appearanceSettingsUrl" class="flint-button flint-button-secondary"
              :title="t('Appearance settings')" :href="appearanceSettingsUrl"><Icon name="settings" /><span>{{ t('Appearance settings') }}</span></Link>
      </header>
      <ShellSlots :entries="props.slots?.['dashboard.before']" :props="props" />
      <p v-if="dashboardEmpty(props, dashboardWidgets, resources)">{{ t('No data yet.') }}</p>
      <DashboardWidgets v-if="dashboardWidgets?.length" :key="dashboardKey(props, dashboardWidgets)" :widgets="dashboardWidgets" :shell="props" />
    </div>
    <section v-if="links.length" class="flint-panel flint-section flint-dashboard-resources" aria-labelledby="resources-heading">
      <h2 id="resources-heading">{{ t('Resources') }}</h2>
      <ul class="flint-dashboard-list">
        <li v-for="resource in links" :key="resource.url">
          <Link :href="resource.url" :aria-description="resource.label || undefined" :title="resource.help ? undefined : resource.tooltip" :data-flint-tooltip="resource.help">
            <Icon :name="resource.icon" /><span>{{ resource.text }}</span>
            <span v-if="resource.label" class="flint-nav-badge" :data-tone="resource.tone" aria-hidden="true">{{ resource.label }}</span>
            <Icon name="chevron" />
          </Link>
        </li>
      </ul>
    </section>
    <ShellSlots :entries="props.slots?.['dashboard.after']" :props="props" />
  </Shell>
</template>
