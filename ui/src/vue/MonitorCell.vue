<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed } from 'vue'
import { cellLabel, type MonitorCell } from '../shared/monitor.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{ cell: MonitorCell }>()
const { t } = useLocale()
const label = computed(() => cellLabel(props.cell, t))
</script>

<template>
  <Link v-if="cell.url" :href="cell.url">{{ label }}</Link>
  <template v-else-if="cell.time">{{ label ? label + ': ' : '' }}<time :datetime="cell.time">{{ cell.time.replace('T', ' ').replace('Z', ' UTC') }}</time></template>
  <span v-else :class="{ 'flint-monitor-status': cell.tone }" :data-tone="cell.tone">{{ label || '–' }}</span>
  <small v-if="cell.note" class="flint-monitor-note">{{ cellLabel(cell.note, t) }}</small>
</template>
