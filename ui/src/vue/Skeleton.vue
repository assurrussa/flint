<script setup lang="ts">
import { computed } from 'vue'
import '../shared/chart.css'

const props = withDefaults(defineProps<{
  lines?: number
  height?: string
  width?: string
  variant?: 'text' | 'circle' | 'rect'
}>(), {
  variant: 'text',
})

const count = computed(() => Math.max(1, Math.min(20, props.lines ?? (props.variant === 'text' ? 3 : 1))))
const resolvedHeight = computed(() => props.height ?? (props.variant === 'circle' ? '2.5rem' : props.variant === 'rect' ? '4rem' : '0.875rem'))
</script>

<template>
  <div class="flint-skeleton-group" aria-hidden="true">
    <span v-for="idx in count" :key="idx" class="flint-skeleton" :data-variant="variant"
          :style="{
            height: resolvedHeight,
            width: width ?? (variant === 'circle' ? resolvedHeight : idx === count && count > 1 && variant === 'text' ? '68%' : '100%'),
          }" />
  </div>
</template>
