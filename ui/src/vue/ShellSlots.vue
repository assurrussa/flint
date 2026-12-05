<script setup lang="ts">
import type { Component } from 'vue'
import registry from 'virtual:flint-slots'
import type { SlotProps } from '../shared/contracts.ts'

import Navigation from './Navigation.vue'
import Breadcrumbs from './Breadcrumbs.vue'

defineProps<{ entries?: { id: string }[], props: SlotProps }>()
const slots = registry as Record<string, Component | undefined>
const previewSlots: Record<string, Component | undefined> = { 'flint.sidebar': Navigation, 'flint.breadcrumbs': Breadcrumbs }
</script>

<template>
  <component :is="(props.rolePreview ? previewSlots : slots)[id]" v-for="{ id } in entries" :key="id" v-bind="props" :data="props.slotProps?.[id]" />
</template>
