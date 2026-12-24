<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, useId, watch } from 'vue'

import { feedbackWithin } from '../shared/feedback.ts'
import { restoreFocus, type FocusTarget } from '../shared/writeState.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = withDefaults(defineProps<{
  open: boolean
  title: string
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
  surface?: 'modal' | 'drawer'
  closeLabel?: string
  focusFallback?: FocusTarget
  showClose?: boolean
}>(), {
  size: 'md',
  surface: 'modal',
  showClose: true,
})

const emit = defineEmits<{ close: [] }>()
const { t } = useLocale()
const dialog = ref<HTMLDialogElement>()
const titleId = useId()
let trigger: HTMLElement | null = null
let releaseFeedback: (() => void) | undefined

function sync(isOpen: boolean) {
  const el = dialog.value
  if (!el) return
  if (isOpen) {
    if (!el.open) {
      trigger = document.activeElement instanceof HTMLElement ? document.activeElement : null
      el.showModal()
    }
    releaseFeedback?.()
    releaseFeedback = feedbackWithin(el)
  } else if (el.open) {
    releaseFeedback?.()
    releaseFeedback = undefined
    el.close()
    restoreFocus(trigger, props.focusFallback)
    trigger = null
  }
}

onMounted(() => sync(props.open))
watch(() => props.open, sync)
onBeforeUnmount(() => {
  releaseFeedback?.()
  releaseFeedback = undefined
  if (dialog.value?.open) {
    dialog.value.close()
    restoreFocus(trigger, props.focusFallback)
  }
})

function handleBackdrop(event: MouseEvent) {
  if (event.target === event.currentTarget) emit('close')
}
</script>

<template>
  <dialog
    ref="dialog"
    class="flint-sdk-dialog"
    :data-surface="surface"
    :data-size="size"
    :aria-labelledby="titleId"
    @cancel.prevent="emit('close')"
    @click="handleBackdrop"
  >
    <header class="flint-dialog-header">
      <h2 :id="titleId">{{ title }}</h2>
      <button
        v-if="showClose"
        type="button"
        class="flint-icon-button"
        :aria-label="closeLabel ?? t('Close')"
        :title="closeLabel ?? t('Close')"
        @click="emit('close')"
      >
        <Icon name="close" />
      </button>
    </header>
    <div class="flint-modal-body">
      <slot />
    </div>
    <footer v-if="$slots.actions" class="flint-sdk-dialog-footer">
      <slot name="actions" />
    </footer>
  </dialog>
</template>
