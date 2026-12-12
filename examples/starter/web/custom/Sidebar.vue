<script setup lang="ts">
import { refreshNavigationBadges, type SlotProps } from '@assurrussa/flint-vue'

defineProps<SlotProps>()
</script>

<template>
  <aside>
    <span data-testid="consumer-sidebar">{{ data?.label }}</span>
    <button type="button" @click="refreshNavigationBadges">
      Refresh products ({{ navigationBadges?.['flint.resource.demo-products']?.count ?? 0 }})
    </button>
  </aside>
</template>
