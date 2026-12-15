<script setup lang="ts">
import type { SlotProps } from '../shared/contracts.ts'
import NotificationBell from './NotificationBell.vue'

defineProps<SlotProps>()
</script>

<template>
  <NotificationBell v-if="notificationCenter" :center="notificationCenter" />
</template>
