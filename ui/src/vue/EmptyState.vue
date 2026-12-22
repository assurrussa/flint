<script setup lang="ts">
import type { IconName } from '../shared/icons.ts'
import Icon from './Icon.vue'
import '../shared/chart.css'

defineProps<{
  title: string
  description?: string
  icon?: IconName
}>()
</script>

<template>
  <div class="flint-empty-state" role="status">
    <Icon v-if="icon" :name="icon" />
    <h3 class="flint-empty-state-title">{{ title }}</h3>
    <p v-if="description" class="flint-empty-state-desc">{{ description }}</p>
    <slot />
  </div>
</template>
