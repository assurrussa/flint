<script setup lang="ts">
import { onMounted, onUnmounted, useTemplateRef } from 'vue'
import { observeTableScroll } from '../shared/tableScroll.ts'

const area = useTemplateRef<HTMLDivElement>('area')
let stop: (() => void) | undefined
onMounted(() => { if (area.value) stop = observeTableScroll(area.value) })
onUnmounted(() => stop?.())
</script>

<template>
  <div ref="area" class="flint-table-wrap"><slot /></div>
</template>
