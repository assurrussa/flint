<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'

import type { ErrorProps } from '../shared/contracts.ts'
import Shell from './Shell.vue'

const props = defineProps<ErrorProps>()
const pageStatus = computed(() => props.error?.status ?? props.status ?? 500)
</script>

<template>
  <Shell :appearance="appearance" :navigation="navigation" :home-url="homeUrl" :title="String(pageStatus)">
    <header class="flint-heading"><h1>{{ pageStatus }}</h1></header>
    <section class="flint-panel flint-section">
      <p>{{ pageStatus === 403 ? 'Access denied.' : 'The requested page could not be shown.' }}</p>
      <Link href="/admin">Return to dashboard</Link>
    </section>
  </Shell>
</template>
