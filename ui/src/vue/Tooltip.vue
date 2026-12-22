<script setup lang="ts">
import { onMounted, onUnmounted, useId } from 'vue'
import { observeTooltips } from '../datagrid/tooltips.ts'

defineProps<{ text: string }>()
const id = useId()
let release: (() => void) | undefined
onMounted(() => { release = observeTooltips(document) })
onUnmounted(() => release?.())
</script>

<template>
  <span class="flint-tooltip" :data-flint-tooltip="text" :data-flint-description="id">
    <slot :id="id" />
    <span :id="id" hidden>{{ text }}</span>
  </span>
</template>
