<script setup lang="ts">
import { computed, ref } from 'vue'
import type { GridImageDisplay, GridValue } from '../contract.ts'
import { gridImageURL } from '../media.ts'

const props = defineProps<{ value?: GridValue; display: GridImageDisplay; alt: string }>()
const src = computed(() => gridImageURL(props.value))
const failed = ref<string>()
</script>
<template>
  <img v-if="src && failed !== src" class="datagrid-image" :data-shape="display" :src="src" :alt="alt"
    loading="lazy" decoding="async" referrerpolicy="no-referrer" @error="failed = src">
  <span v-else class="datagrid-image-empty" :data-shape="display">—</span>
</template>
