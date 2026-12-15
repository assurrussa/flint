<script setup lang="ts">
import type { FocusTarget } from '../shared/writeState.ts'
import DialogSurface from './DialogSurface.vue'

withDefaults(defineProps<{
  open: boolean
  title: string
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
  closeLabel?: string
  focusFallback?: FocusTarget
}>(), {
  size: 'md',
})

const emit = defineEmits<{ close: [] }>()
</script>

<template>
  <DialogSurface
    :open="open"
    :title="title"
    :size="size"
    surface="drawer"
    :close-label="closeLabel"
    :focus-fallback="focusFallback"
    @close="emit('close')"
  >
    <slot />
    <template v-if="$slots.actions" #actions>
      <slot name="actions" />
    </template>
  </DialogSurface>
</template>
