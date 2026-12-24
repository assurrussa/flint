<script setup lang="ts">
import { Card, Columns } from '@assurrussa/flint-vue'
</script>

<template>
  <Columns :cols="2" gap="md">
    <Card title="Revenue"><p>$42,800</p></Card>
    <Card title="Orders"><p>184</p></Card>
  </Columns>
</template>
