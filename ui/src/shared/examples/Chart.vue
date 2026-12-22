<script setup lang="ts">
import { ref } from 'vue'
import { Chart } from '@assurrussa/flint-vue'

const period = ref('7d')
const series = [
  { key: 'orders', label: 'Orders', tone: 'accent' as const, points: [{ label: 'Mon', value: 18 }, { label: 'Tue', value: 26 }, { label: 'Wed', value: 22 }, { label: 'Thu', value: 34 }] },
  { key: 'refunds', label: 'Refunds', tone: 'warning' as const, points: [{ label: 'Mon', value: 2 }, { label: 'Tue', value: 3 }, { label: 'Wed', value: 1 }, { label: 'Thu', value: 2 }] },
]
</script>

<template>
  <Chart type="area" title="Weekly volume" :series="series"
         :periods="[{ value: '7d', label: '7d' }, { value: '30d', label: '30d' }]"
         :active-period="period" @period-change="period = $event" />
</template>
