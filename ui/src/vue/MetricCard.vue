<script setup lang="ts">
import type { IconName } from '../shared/icons.ts'
import type { MetricDeltaTone } from '../shared/primitives.ts'
import Badge from './Badge.vue'
import Icon from './Icon.vue'
import '../shared/chart.css'

withDefaults(defineProps<{
  label: string
  value: string | number
  delta?: string
  deltaTone?: MetricDeltaTone
  hint?: string
  icon?: IconName
}>(), {
  deltaTone: 'neutral',
})
</script>

<template>
  <section class="flint-metric-card" :aria-label="label">
    <div class="flint-metric-card-top">
      <span>{{ label }}</span>
      <Icon v-if="icon" :name="icon" />
    </div>
    <div class="flint-metric-card-value-row">
      <strong class="flint-metric-card-value">{{ value }}</strong>
      <Badge v-if="delta" :tone="deltaTone">{{ delta }}</Badge>
    </div>
    <p v-if="hint" class="flint-metric-card-hint">{{ hint }}</p>
    <slot />
  </section>
</template>
