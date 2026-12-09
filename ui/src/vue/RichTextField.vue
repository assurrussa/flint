<script setup lang="ts">
import { onMounted, onUnmounted, ref, watchEffect } from 'vue'
import type { RichTextOptions, mountRichText } from '../shared/richText.ts'
import { useLocale } from './locale.ts'

const props = defineProps<Omit<RichTextOptions, 'labels' | 'change'>>()
const emit = defineEmits<{ change: [value: string] }>()
const { t } = useLocale()
const root = ref<HTMLDivElement>()
const unavailable = ref(false)
let instance: ReturnType<typeof mountRichText> | undefined
let disposed = false

function options(): RichTextOptions {
  return {
    id: props.id, value: props.value, disabled: props.disabled, required: props.required, errorId: props.errorId, images: props.images,
    change: value => emit('change', value),
    labels: {
      format: t('Text formatting'), bold: t('Bold'), italic: t('Italic'),
      unavailable: t('This formatted content cannot be opened.'),
      images: {
        insert: t('Insert image'), close: t('Close'), unavailable: t('Image unavailable.'),
        previous: t('Move image up'), next: t('Move image down'), remove: t('Remove image from text'),
      },
    },
  }
}
watchEffect(() => {
  const next = options()
  instance?.update(next)
})
onMounted(async () => {
  try {
    const { mountRichText } = await import('../shared/richText.ts')
    if (!disposed && root.value) instance = mountRichText(root.value, options())
  } catch {
    if (!disposed) unavailable.value = true
  }
})
onUnmounted(() => {
  disposed = true
  instance?.destroy()
})
</script>

<template>
  <div ref="root" class="flint-richtext" />
  <p v-if="unavailable" role="status" class="flint-field-error">{{ t('This formatted content cannot be opened.') }}</p>
</template>
