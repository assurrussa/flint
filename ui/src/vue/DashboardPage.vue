<script setup lang="ts">
import { Link } from '@inertiajs/vue3'

import { appearanceURL } from '../shared/appearance.ts'
import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import Shell from './Shell.vue'

defineProps<ShellProps & { resources: NavigationLink[] }>()
</script>

<template>
  <Shell :appearance="appearance" :navigation="navigation" :home-url="homeUrl" title="Dashboard" active="/admin">
    <header class="flint-heading">
      <h1>Dashboard</h1>
      <Link class="flint-button flint-button-secondary" :href="appearanceURL">Appearance settings</Link>
    </header>
    <section class="flint-panel flint-section" aria-labelledby="resources-heading">
      <h2 id="resources-heading">Resources</h2>
      <ul v-if="resources.length" class="flint-dashboard-list">
        <li v-for="resource in resources" :key="resource.url">
          <Link :href="resource.url">{{ resource.title }}<span aria-hidden="true">→</span></Link>
        </li>
      </ul>
      <p v-else>No resources are available.</p>
    </section>
  </Shell>
</template>
