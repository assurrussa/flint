<script setup lang="ts">
import { Button, Card } from '@assurrussa/flint-vue'
</script>

<template>
  <Card title="API status" description="Live webhook delivery health">
    <template #actions><Button variant="secondary">Inspect</Button></template>
    <p>99.98% of deliveries succeeded over the last 24 hours.</p>
  </Card>
</template>
