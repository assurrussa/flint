<script setup lang="ts">
import { nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'
import type { IconName } from '../shared/icons.ts'
import { attachFloatingPosition, supportsAnchorPosition, supportsPopoverApi } from '../shared/popoverPosition.ts'
import type { DropdownMenuItem } from '../shared/primitives.ts'
import Icon from './Icon.vue'
import '../shared/chart.css'

const props = withDefaults(defineProps<{
  label: string
  icon?: IconName
  items: readonly DropdownMenuItem[]
  align?: 'start' | 'end'
}>(), {
  align: 'start',
})

const open = ref(false)
const wrapRef = ref<HTMLElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const menuRef = ref<HTMLDivElement | null>(null)
const menuId = useId()
const anchor = '--flint-menu-' + menuId.replace(/[^a-zA-Z0-9_-]/g, '')
const useAnchor = supportsAnchorPosition()
const triggerStyle = useAnchor ? { anchorName: anchor } : undefined
const menuStyle = useAnchor ? { positionAnchor: anchor } : undefined
let pendingFocus: 'first' | 'last' | null = null
let detachPosition: (() => void) | undefined

function menuButtons() {
  return Array.from(menuRef.value?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)') ?? [])
}

function onPointer(event: PointerEvent) {
  const target = event.target as Node
  if (wrapRef.value && !wrapRef.value.contains(target) && !menuRef.value?.contains(target)) open.value = false
}

function onKey(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    open.value = false
    triggerRef.value?.focus()
    return
  }
  if (event.key === 'Tab') {
    open.value = false
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  const inside = wrapRef.value?.contains(document.activeElement) || menuRef.value?.contains(document.activeElement)
  if (!inside) return
  const buttons = menuButtons()
  if (!buttons.length) return
  event.preventDefault()
  const idx = buttons.indexOf(document.activeElement as HTMLButtonElement)
  if (event.key === 'Home') buttons[0]!.focus()
  else if (event.key === 'End') buttons[buttons.length - 1]!.focus()
  else if (event.key === 'ArrowDown') buttons[(idx + 1) % buttons.length]!.focus()
  else if (event.key === 'ArrowUp') buttons[(idx <= 0 ? buttons.length : idx) - 1]!.focus()
}

function onTriggerKeyDown(event: KeyboardEvent) {
  if (open.value) return
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    pendingFocus = event.key === 'ArrowUp' ? 'last' : 'first'
    open.value = true
  }
}

function teardownMenu() {
  detachPosition?.()
  detachPosition = undefined
  const menu = menuRef.value
  if (supportsPopoverApi(menu)) {
    try { if (menu!.matches(':popover-open')) menu!.hidePopover() } catch { /* ignore */ }
  }
}

watch(open, active => {
  if (typeof document === 'undefined') return
  if (active) {
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey, true)
    void nextTick(() => {
      const menu = menuRef.value
      if (!menu) return
      if (supportsPopoverApi(menu)) {
        try { if (!menu.matches(':popover-open')) menu.showPopover() } catch { /* fallback */ }
      }
      detachPosition?.()
      detachPosition = attachFloatingPosition(triggerRef.value, menu, props.align)
      if (pendingFocus) {
        const buttons = menuButtons()
        const target = pendingFocus === 'last' ? buttons[buttons.length - 1] : buttons[0]
        target?.focus()
        pendingFocus = null
      }
    })
  } else {
    document.removeEventListener('pointerdown', onPointer)
    document.removeEventListener('keydown', onKey, true)
    teardownMenu()
  }
})

watch(() => props.align, align => {
  if (!open.value || !menuRef.value) return
  detachPosition?.()
  detachPosition = attachFloatingPosition(triggerRef.value, menuRef.value, align)
})

onBeforeUnmount(() => {
  if (typeof document === 'undefined') return
  document.removeEventListener('pointerdown', onPointer)
  document.removeEventListener('keydown', onKey, true)
  teardownMenu()
})

function choose(item: DropdownMenuItem) {
  open.value = false
  triggerRef.value?.focus()
  item.onSelect?.()
}
</script>

<template>
  <div ref="wrapRef" class="flint-popover-wrap">
    <button ref="triggerRef" type="button" class="flint-button flint-button-secondary" :style="triggerStyle"
            aria-haspopup="menu" :aria-expanded="open" :aria-controls="menuId"
            @keydown="onTriggerKeyDown" @click="open = !open">
      <Icon v-if="icon" :name="icon" />
      <span>{{ label }}</span>
      <Icon name="down" />
    </button>
    <div v-if="open" ref="menuRef" :id="menuId" popover="manual" :style="menuStyle"
         class="flint-popover-panel flint-dropdown-menu" :data-align="align === 'end' ? 'end' : undefined" role="menu">
      <template v-for="item in items" :key="item.key">
        <div v-if="item.separatorBefore" class="flint-dropdown-separator" role="separator" />
        <button type="button" role="menuitem" class="flint-dropdown-item"
                :disabled="item.disabled" :data-tone="item.tone === 'danger' ? 'danger' : undefined"
                @click="choose(item)">
          <Icon v-if="item.icon" :name="item.icon" />
          <span>{{ item.label }}</span>
        </button>
      </template>
    </div>
  </div>
</template>
