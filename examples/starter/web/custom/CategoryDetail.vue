<script setup lang="ts">
import type { RecordDetailProps } from '@assurrussa/flint-vue'

defineProps<RecordDetailProps>()
</script>

<template>
  <article data-testid="consumer-category-detail" :data-record-id="id">
    <strong>{{ values.name }}</strong>
    <p>{{ values.description }}</p>
  </article>
</template>
