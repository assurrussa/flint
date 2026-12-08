<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed } from 'vue'
import { cellLabel, monitorTime, removeWake, type MonitorCell } from '../shared/monitor.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{ cell: MonitorCell }>()
const { t, locale } = useLocale()
const label = computed(() => cellLabel(props.cell, t))
</script>

<template>
  <button v-if="cell.remove" type="button" class="flint-button flint-button-secondary" @click="removeWake(cell, t, () => router.reload())">{{ label }}</button>
  <Link v-else-if="cell.url" :href="cell.url">{{ label }}</Link>
  <template v-else-if="cell.time">{{ label ? label + ': ' : '' }}<time :datetime="cell.time" :title="cell.time">{{ monitorTime(cell.time, cell.localTime, locale.language) }}</time></template>
  <span v-else :class="{ 'flint-monitor-status': cell.tone }" :data-tone="cell.tone">{{ label || '–' }}</span>
  <small v-if="cell.note" class="flint-monitor-note">{{ cellLabel(cell.note, t) }}</small>
</template>
