<script setup lang="ts">
import type { ColumnsProps } from '../shared/primitives.ts'
import '../shared/display.css'

withDefaults(defineProps<ColumnsProps>(), {
  cols: 2,
  gap: 'md',
})
</script>

<template>
  <div :class="['flint-columns', className]" :data-cols="cols" :data-gap="gap">
    <slot />
  </div>
</template>
