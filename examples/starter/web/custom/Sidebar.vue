<script setup lang="ts">
import type { SlotProps } from '@assurrussa/flint-vue'

defineProps<SlotProps>()
</script>

<template>
  <aside data-testid="consumer-sidebar">{{ data?.label }}</aside>
</template>
