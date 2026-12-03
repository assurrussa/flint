<script setup lang="ts">
import ModeSelect from './ModeSelect.vue'

defineOptions({ inheritAttrs: false })
defineProps<{ themeUrl?: string }>()
</script>

<template>
  <ModeSelect v-if="themeUrl" label="Personal color mode" :url="themeUrl" />
</template>
