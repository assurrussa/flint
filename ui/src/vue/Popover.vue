<script setup lang="ts">
import { computed, onBeforeUnmount, ref, useId, watch } from 'vue'
import '../shared/chart.css'

const props = withDefaults(defineProps<{
  label: string
  align?: 'start' | 'end'
  open?: boolean
  onOpenChange?: (open: boolean) => void
}>(), {
  align: 'start',
  open: undefined,
})

const emit = defineEmits<{ 'update:open': [open: boolean] }>()
const uncontrolled = ref(false)
const isOpen = computed(() => props.open ?? uncontrolled.value)
const wrapRef = ref<HTMLElement | null>(null)
const panelId = useId()

function setOpen(next: boolean) {
  if (props.open === undefined) uncontrolled.value = next
  props.onOpenChange?.(next)
  emit('update:open', next)
}

function onPointer(event: PointerEvent) {
  if (wrapRef.value && !wrapRef.value.contains(event.target as Node)) setOpen(false)
}

function onKey(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  if (event.key === 'Escape') {
    setOpen(false)
    wrapRef.value?.querySelector<HTMLButtonElement>('button')?.focus()
  }
}

watch(isOpen, active => {
  if (typeof document === 'undefined') return
  if (active) {
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey)
  } else {
    document.removeEventListener('pointerdown', onPointer)
    document.removeEventListener('keydown', onKey)
  }
}, { immediate: true })

onBeforeUnmount(() => {
  if (typeof document === 'undefined') return
  document.removeEventListener('pointerdown', onPointer)
  document.removeEventListener('keydown', onKey)
})
</script>

<template>
  <div ref="wrapRef" class="flint-popover-wrap">
    <button type="button" class="flint-button flint-button-secondary"
            :aria-expanded="isOpen" :aria-controls="panelId" @click="setOpen(!isOpen)">
      <slot name="trigger">{{ label }}</slot>
    </button>
    <div v-if="isOpen" :id="panelId" class="flint-popover-panel"
         :data-align="align === 'end' ? 'end' : undefined" role="dialog" :aria-label="label">
      <slot />
    </div>
  </div>
</template>
