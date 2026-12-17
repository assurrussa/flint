<script setup lang="ts">
import { ref, useId } from 'vue'
defineProps<{ text: string }>()
const id = useId()
const dismissed = ref(false)
function dismiss(event: KeyboardEvent) {
  if (!dismissed.value) {
    event.stopPropagation()
    dismissed.value = true
  }
}
</script>

<template>
  <span class="flint-tooltip" @pointerenter="dismissed = false" @focusin="dismissed = false" @keydown.esc="dismiss">
    <slot :id="id" />
    <span :id="id" role="tooltip" :hidden="dismissed">{{ text }}</span>
  </span>
</template>
