<script setup lang="ts">
import { Button, EmptyState } from '@assurrussa/flint-vue'
</script>

<template>
  <EmptyState icon="package" title="No shipments yet" description="Create the first shipment to track delivery milestones.">
    <Button icon="plus">New shipment</Button>
  </EmptyState>
</template>
