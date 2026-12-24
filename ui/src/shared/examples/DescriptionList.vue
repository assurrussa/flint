<script setup lang="ts">
import { DescriptionList } from '@assurrussa/flint-vue'
</script>

<template>
  <DescriptionList :columns="2" :items="[
    { label: 'Order ID', value: '#1042' },
    { label: 'Status', value: 'Paid' },
  ]" />
</template>
