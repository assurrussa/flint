<script setup lang="ts">
import type { PageProps } from '@assurrussa/flint-vue'

type Counts = { daily: number[], metricsUrl: string }
defineProps<PageProps<Counts>>()
</script>

<template>
  <h1>{{ page.title }}</h1>
  <ol aria-label="Daily visits">
    <li v-for="(count, day) in data.daily" :key="day">{{ count }}</li>
  </ol>
</template>
