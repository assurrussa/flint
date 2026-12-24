<script setup lang="ts">
import { onBeforeUnmount, ref, useId, watch } from 'vue'

import { attachFloatingPosition } from '../shared/popoverPosition.ts'
import Icon from './Icon.vue'

const props = defineProps<{ label: string, inline?: boolean }>()
const id = useId()
const trigger = ref<HTMLButtonElement | null>(null)
const popup = ref<HTMLDivElement | null>(null)
let detach: (() => void) | undefined

function closeForAction(event: MouseEvent) {
  if (event.target instanceof Element && event.target.closest('button:not(:disabled), a')) popup.value?.hidePopover()
}

function onToggle(event: Event) {
  const state = (event as ToggleEvent).newState
  detach?.()
  detach = state === 'open' ? attachFloatingPosition(trigger.value, popup.value, 'end') : undefined
}

watch(() => props.inline, inline => {
  if (inline) {
    detach?.()
    detach = undefined
  }
})

onBeforeUnmount(() => {
  detach?.()
})
</script>

<template>
  <slot v-if="inline" />
  <template v-else>
    <button ref="trigger" class="flint-list-action" type="button" :popovertarget="id" :aria-label="label" :title="label">
      <Icon name="more" />
    </button>
    <div :id="id" ref="popup" class="flint-list-popover" popover="auto" :aria-label="label" role="group"
         @toggle="onToggle" @click.capture="closeForAction">
      <slot />
    </div>
  </template>
</template>
