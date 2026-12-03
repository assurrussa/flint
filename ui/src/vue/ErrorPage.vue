<script setup lang="ts">
import type { ErrorProps } from '../shared/contracts.ts'
import Shell from './Shell.vue'

defineProps<ErrorProps>()
</script>

<template>
  <Shell :navigation="navigation" :home-url="homeUrl" :title="String(status)">
    <header class="flint-heading"><h1>{{ status }}</h1></header>
    <p>{{ status === 403 ? 'Access denied.' : 'The requested page could not be shown.' }}</p>
  </Shell>
</template>
