<script setup lang="ts">
import type { StackProps } from '../shared/primitives.ts'
import '../shared/display.css'

withDefaults(defineProps<StackProps>(), {
  direction: 'vertical',
  gap: 'md',
  wrap: false,
})
</script>

<template>
  <div :class="['flint-stack', className]" :data-direction="direction" :data-gap="gap"
       :data-align="align" :data-wrap="wrap ? 'true' : undefined">
    <slot />
  </div>
</template>
