<script setup lang="ts">
import { onBeforeUnmount, ref, useId, watch } from 'vue'
import type { IconName } from '../shared/icons.ts'
import type { DropdownMenuItem } from '../shared/primitives.ts'
import Icon from './Icon.vue'
import '../shared/chart.css'

withDefaults(defineProps<{
  label: string
  icon?: IconName
  items: readonly DropdownMenuItem[]
  align?: 'start' | 'end'
}>(), {
  align: 'start',
})

const open = ref(false)
const wrapRef = ref<HTMLElement | null>(null)
const menuId = useId()

function onPointer(event: PointerEvent) {
  if (wrapRef.value && !wrapRef.value.contains(event.target as Node)) open.value = false
}

function onKey(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  if (event.key === 'Escape') {
    open.value = false
    wrapRef.value?.querySelector<HTMLButtonElement>('button')?.focus()
    return
  }
  if (event.key === 'Tab') {
    open.value = false
    return
  }
  if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
  if (!wrapRef.value?.contains(document.activeElement)) return
  const buttons = Array.from(wrapRef.value?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)') ?? [])
  if (!buttons.length) return
  event.preventDefault()
  const idx = buttons.indexOf(document.activeElement as HTMLButtonElement)
  if (event.key === 'Home') buttons[0]!.focus()
  else if (event.key === 'End') buttons[buttons.length - 1]!.focus()
  else if (event.key === 'ArrowDown') buttons[(idx + 1) % buttons.length]!.focus()
  else if (event.key === 'ArrowUp') buttons[(idx <= 0 ? buttons.length : idx) - 1]!.focus()
}

watch(open, active => {
  if (typeof document === 'undefined') return
  if (active) {
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey)
  } else {
    document.removeEventListener('pointerdown', onPointer)
    document.removeEventListener('keydown', onKey)
  }
})

onBeforeUnmount(() => {
  if (typeof document === 'undefined') return
  document.removeEventListener('pointerdown', onPointer)
  document.removeEventListener('keydown', onKey)
})

function choose(item: DropdownMenuItem) {
  open.value = false
  wrapRef.value?.querySelector<HTMLButtonElement>('button')?.focus()
  item.onSelect?.()
}
</script>

<template>
  <div ref="wrapRef" class="flint-popover-wrap">
    <button type="button" class="flint-button flint-button-secondary"
            aria-haspopup="menu" :aria-expanded="open" :aria-controls="menuId" @click="open = !open">
      <Icon v-if="icon" :name="icon" />
      <span>{{ label }}</span>
      <Icon name="down" />
    </button>
    <div v-if="open" :id="menuId" class="flint-popover-panel flint-dropdown-menu"
         :data-align="align === 'end' ? 'end' : undefined" role="menu">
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
