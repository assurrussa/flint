<script setup lang="ts">
import { Badge, Stack } from '@assurrussa/flint-vue'
</script>

<template>
  <Stack direction="horizontal" gap="sm" wrap>
    <Badge tone="info">Pending</Badge>
    <Badge tone="success">Published</Badge>
  </Stack>
</template>
