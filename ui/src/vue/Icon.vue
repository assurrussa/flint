<script setup lang="ts">
import { icons, type IconName } from '../shared/icons.ts'
defineProps<{ name: IconName }>()
</script>

<template>
  <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor"
       stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
    <path :d="icons[name]" />
  </svg>
</template>
