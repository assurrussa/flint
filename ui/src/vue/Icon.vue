<script setup lang="ts">
import { computed } from 'vue'
import { resolveIcon, type IconName } from '../shared/icons.ts'

const props = defineProps<{ name: IconName }>()
const icon = computed(() => resolveIcon(props.name))
</script>

<template>
  <svg :viewBox="icon.viewBox" width="20" height="20" fill="none" stroke="currentColor"
       stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
    <path v-for="(d, i) in icon.paths" :key="i" :d="d" />
  </svg>
</template>
