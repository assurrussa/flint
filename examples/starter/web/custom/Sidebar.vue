<script setup lang="ts">
import { Button, refreshNavigationBadges, type SlotProps } from '@assurrussa/flint-vue'

defineProps<SlotProps>()
</script>

<template>
  <aside>
    <span data-testid="consumer-sidebar">{{ data?.label }}</span>
    <Button variant="secondary" icon="refresh" @click="refreshNavigationBadges">
      Refresh products ({{ navigationBadges?.['flint.resource.demo-products']?.count ?? 0 }})
    </Button>
  </aside>
</template>
