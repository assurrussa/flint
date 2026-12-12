<script setup lang="ts">
import { ref } from 'vue'

import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const { t } = useLocale()
const { prefix = '' } = defineProps<{ prefix?: string }>()
const dialog = ref<HTMLDialogElement>()
const image = ref<{ src: string, alt: string }>()
const actualSize = ref(false)
const failed = ref(false)
const naturalSize = ref<{ inlineSize: string, blockSize: string }>()
function rememberSize(event: Event) {
  if (event.currentTarget instanceof HTMLImageElement) {
    naturalSize.value = { inlineSize: `${event.currentTarget.naturalWidth}px`, blockSize: `${event.currentTarget.naturalHeight}px` }
  }
}
function show(src: string, alt: string) {
  actualSize.value = false
  failed.value = false
  naturalSize.value = undefined
  image.value = { src, alt }
  dialog.value?.showModal()
}
function dismissBackdrop(event: MouseEvent) {
  if (event.target === event.currentTarget) dialog.value?.close()
}
defineExpose({ show })
</script>

<template>
  <dialog ref="dialog" class="flint-image-preview flint-list-dialog" :aria-labelledby="prefix + 'flint-image-preview-title'"
    @close="image = undefined" @click="dismissBackdrop">
    <div class="flint-image-preview-panel">
      <header>
        <h2 :id="prefix + 'flint-image-preview-title'">{{ image?.alt || t('Image preview') }}</h2>
        <button class="flint-list-action" type="button" :aria-label="t('Close image preview')" @click="dialog?.close()">
          <Icon name="close" />
        </button>
      </header>
      <template v-if="image">
        <div class="flint-image-preview-body" :tabindex="actualSize ? 0 : undefined" :data-actual="actualSize || undefined">
          <p v-if="failed" role="status">{{ t('Image could not be loaded.') }}</p>
          <img v-else :src="image.src" :alt="image.alt" referrerpolicy="no-referrer" :style="actualSize ? naturalSize : undefined" @load="rememberSize" @error="failed = true">
        </div>
        <footer v-if="!failed">
          <button class="flint-button flint-button-secondary" type="button" :disabled="!naturalSize" @click="actualSize = !actualSize">
            {{ t(actualSize ? 'Fit to window' : 'Actual size') }}
          </button>
        </footer>
      </template>
    </div>
  </dialog>
</template>
