<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  tone?: 'info' | 'warning' | 'error' | 'danger' | 'success'
  title?: string
  role?: 'alert' | 'status'
}>(), {
  tone: 'error',
})

const normalizedTone = computed(() => props.tone === 'danger' ? 'error' : props.tone)
const ariaRole = computed(() => props.role ?? (normalizedTone.value === 'error' || normalizedTone.value === 'warning' ? 'alert' : 'status'))
</script>

<template>
  <div :role="ariaRole" class="flint-alert" :data-tone="normalizedTone !== 'error' ? normalizedTone : undefined">
    <strong v-if="title" class="flint-alert-title">{{ title }}</strong>
    <div><slot /></div>
    <div v-if="$slots.actions" class="flint-actions"><slot name="actions" /></div>
  </div>
</template>
