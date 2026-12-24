<script setup lang="ts">
import { ref } from 'vue'
import { DropdownMenu } from '@assurrussa/flint-vue'

const last = ref('None')
const items = [
  { key: 'export', label: 'Export CSV', icon: 'download', onSelect: () => { last.value = 'Export CSV' } },
  { key: 'archive', label: 'Archive', icon: 'trash', tone: 'danger' as const, separatorBefore: true, onSelect: () => { last.value = 'Archive' } },
]
</script>

<template>
  <div>
    <DropdownMenu label="Order actions" icon="more" :items="items" />
    <p>Selected: {{ last }}</p>
  </div>
</template>
