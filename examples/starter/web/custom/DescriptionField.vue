<script setup lang="ts">
import type { VueFieldProps } from '@assurrussa/flint-vue'

const props = defineProps<VueFieldProps>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

function update(event: Event) {
  if (event.target instanceof HTMLTextAreaElement) {
    emit('update:modelValue', event.target.value)
  }
}
</script>

<template>
  <textarea
    :id="props.id"
    :value="String(props.modelValue ?? '')"
    :disabled="props.disabled"
    data-testid="demo-description"
    rows="5"
    @input="update"
  />
</template>

<style scoped>
textarea {
  background-color: var(--flint-input-background);
  border-color: var(--flint-input-border);
  color: var(--flint-ink);
}
</style>
