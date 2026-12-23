<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import { attachFloatingPosition, supportsAnchorPosition, supportsPopoverApi } from '../shared/popoverPosition.ts'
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
const triggerRef = ref<HTMLButtonElement | null>(null)
const panelRef = ref<HTMLDivElement | null>(null)
const panelId = useId()
const anchor = '--flint-pop-' + panelId.replace(/[^a-zA-Z0-9_-]/g, '')
const useAnchor = supportsAnchorPosition()
const triggerStyle = useAnchor ? { anchorName: anchor } : undefined
const panelStyle = useAnchor ? { positionAnchor: anchor } : undefined
let detachPosition: (() => void) | undefined

function setOpen(next: boolean) {
  if (props.open === undefined) uncontrolled.value = next
  props.onOpenChange?.(next)
  emit('update:open', next)
}

function onPointer(event: PointerEvent) {
  const target = event.target as Node
  if (wrapRef.value && !wrapRef.value.contains(target) && !panelRef.value?.contains(target)) setOpen(false)
}

function onKey(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    setOpen(false)
    triggerRef.value?.focus()
  }
}

function teardownPanel() {
  detachPosition?.()
  detachPosition = undefined
  const panel = panelRef.value
  if (supportsPopoverApi(panel)) {
    try { if (panel!.matches(':popover-open')) panel!.hidePopover() } catch { /* ignore */ }
  }
}

watch(isOpen, active => {
  if (typeof document === 'undefined') return
  if (active) {
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey, true)
    void nextTick(() => {
      const panel = panelRef.value
      if (!panel) return
      if (supportsPopoverApi(panel)) {
        try { if (!panel.matches(':popover-open')) panel.showPopover() } catch { /* fallback */ }
      }
      detachPosition?.()
      detachPosition = attachFloatingPosition(triggerRef.value, panel, props.align)
      const first = panel.querySelector<HTMLElement>('button:not(:disabled), a[href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])')
      ;(first ?? panel).focus({ preventScroll: true })
    })
  } else {
    document.removeEventListener('pointerdown', onPointer)
    document.removeEventListener('keydown', onKey, true)
    teardownPanel()
  }
}, { immediate: true })

watch(() => props.align, align => {
  if (!isOpen.value || !panelRef.value) return
  detachPosition?.()
  detachPosition = attachFloatingPosition(triggerRef.value, panelRef.value, align)
})

onBeforeUnmount(() => {
  if (typeof document === 'undefined') return
  document.removeEventListener('pointerdown', onPointer)
  document.removeEventListener('keydown', onKey, true)
  teardownPanel()
})
</script>

<template>
  <div ref="wrapRef" class="flint-popover-wrap">
    <button ref="triggerRef" type="button" class="flint-button flint-button-secondary" :style="triggerStyle"
            :aria-expanded="isOpen" :aria-controls="panelId" @click="setOpen(!isOpen)">
      <slot name="trigger">{{ label }}</slot>
    </button>
    <div v-if="isOpen" ref="panelRef" :id="panelId" popover="manual" tabindex="-1" :style="panelStyle"
         class="flint-popover-panel" :data-align="align === 'end' ? 'end' : undefined" role="dialog" :aria-label="label">
      <slot />
    </div>
  </div>
</template>
