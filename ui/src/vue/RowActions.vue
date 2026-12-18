<script setup lang="ts">
import { ref, useId } from 'vue'

import Icon from './Icon.vue'

defineProps<{ label: string, inline?: boolean }>()
const id = useId()
const popup = ref<HTMLDivElement | null>(null)
function closeForAction(event: MouseEvent) {
  if (event.target instanceof Element && event.target.closest('button:not(:disabled), a')) popup.value?.hidePopover()
}
</script>

<template>
  <slot v-if="inline" />
  <template v-else>
    <button class="flint-list-action" type="button" :popovertarget="id" :aria-label="label" :title="label">
      <Icon name="more" />
    </button>
    <div :id="id" ref="popup" class="flint-list-popover" popover="auto" :aria-label="label" role="group" @click.capture="closeForAction">
      <slot />
    </div>
  </template>
</template>
