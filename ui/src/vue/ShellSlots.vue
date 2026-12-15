<script setup lang="ts">
import type { Component } from 'vue'
import registry from 'virtual:flint-slots'
import type { SlotProps } from '../shared/contracts.ts'

defineProps<{ entries?: { id: string }[], props: SlotProps<unknown> }>()
const slots = registry as Record<string, Component | undefined>
</script>

<template>
  <component :is="slots[id]" v-for="{ id } in entries" :key="id" v-bind="props" :data="props.slotProps?.[id]" />
</template>
