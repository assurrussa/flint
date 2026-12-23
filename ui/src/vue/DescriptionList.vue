<script setup lang="ts">
import type { DescriptionListProps } from '../shared/primitives.ts'
import '../shared/display.css'

withDefaults(defineProps<DescriptionListProps>(), {
  columns: 1,
})
</script>

<template>
  <dl :class="['flint-dl', className]" :data-cols="columns">
    <div v-for="(item, idx) in items" :key="item.key ?? `${item.label}-${idx}`" class="flint-dl-item">
      <dt>{{ item.label }}</dt>
      <dd>{{ item.value == null || item.value === '' ? '—' : String(item.value) }}</dd>
    </div>
  </dl>
</template>
