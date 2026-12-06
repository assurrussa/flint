<script setup lang="ts">
import { computed, ref } from 'vue'
import type { GridImageDisplay, GridValue } from '../contract.ts'
import { gridImageURL } from '../media.ts'

const props = defineProps<{ value?: GridValue; display: GridImageDisplay; alt: string; preview?: { label: string; open: (src: string, alt: string) => void }; detail?: boolean }>()
const src = computed(() => gridImageURL(props.value))
const failed = ref<string>()
</script>
<template>
  <template v-if="src && failed !== src">
    <component :is="preview ? 'button' : 'span'" v-bind="preview ? { type: 'button', 'aria-label': preview.label, class: 'datagrid-image-trigger' } : {}"
      @click="preview?.open(src, alt)">
      <img class="datagrid-image" :data-shape="display" :data-detail="detail || undefined" :src="src" :alt="alt"
        loading="lazy" decoding="async" referrerpolicy="no-referrer" @error="failed = src">
    </component>
  </template>
  <span v-else class="datagrid-image-empty" :data-shape="display">—</span>
</template>
