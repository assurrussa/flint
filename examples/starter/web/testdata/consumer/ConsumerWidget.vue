<script setup lang="ts">
import type { CustomWidgetProps } from '@assurrussa/flint-vue'

interface ApprovalWidgetData {
  summary: string
  pending: number
}

defineProps<CustomWidgetProps<ApprovalWidgetData>>()
</script>

<template>
  <div data-consumer-widget="approval-summary">
    <p>{{ data?.summary }}</p>
    <strong>{{ data?.pending ?? 0 }}</strong>
  </div>
</template>
