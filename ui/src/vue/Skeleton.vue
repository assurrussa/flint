<script setup lang="ts">
import { computed } from 'vue'
import '../shared/chart.css'

const props = withDefaults(defineProps<{
  lines?: number
  height?: string
  width?: string
}>(), {
  lines: 3,
  height: '0.875rem',
})

const count = computed(() => Math.max(1, Math.min(20, props.lines)))
</script>

<template>
  <div class="flint-skeleton-group" aria-hidden="true">
    <span v-for="idx in count" :key="idx" class="flint-skeleton"
          :style="{ height, width: width ?? (idx === count && count > 1 ? '68%' : '100%') }" />
  </div>
</template>
