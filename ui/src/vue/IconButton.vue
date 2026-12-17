<script setup lang="ts">
import type { IconName } from '../shared/icons.ts'
import Icon from './Icon.vue'
defineProps<{ icon: IconName, label: string }>()
</script>

<template>
  <button type="button" class="flint-icon-button" :aria-label="label" :title="label"><Icon :name="icon" /></button>
</template>
