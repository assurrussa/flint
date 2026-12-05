<script setup lang="ts">
import { panelURL } from '../shared/panelPath.ts'
import { Link } from '@inertiajs/vue3'

import { appearanceURL } from '../shared/appearance.ts'
import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps & { resources?: NavigationLink[] }>()
const { locale, t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t('Dashboard')" :active="panelURL()">
    <header class="flint-heading">
      <h1>{{ t('Dashboard') }}</h1>
      <Link v-if="navigation?.some(link => link.url === appearanceURL) || profile?.settingsUrl"
            class="flint-button flint-button-secondary" :href="appearanceURL">{{ t('Appearance settings') }}</Link>
    </header>
    <section class="flint-panel flint-section" aria-labelledby="resources-heading">
      <h2 id="resources-heading">{{ t('Resources') }}</h2>
      <ul v-if="resources?.length" class="flint-dashboard-list">
        <li v-for="resource in resources" :key="resource.url">
          <Link :href="resource.url">{{ localized(locale.language, resource.title, resource.titles) }}<span aria-hidden="true">→</span></Link>
        </li>
      </ul>
      <p v-else>{{ t('No resources are available.') }}</p>
    </section>
  </Shell>
</template>
