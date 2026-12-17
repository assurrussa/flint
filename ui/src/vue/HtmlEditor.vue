<script setup lang="ts" generic="T extends string | null = string">
import { onMounted, onUnmounted, ref, watch } from 'vue'
import type { HtmlEditorOptions, mountHtmlEditor } from '../shared/htmlEditor.ts'
import { useLocale } from './locale.ts'
import '../shared/editorMedia.css'

const props = defineProps<Omit<HtmlEditorOptions<T>, 'change'>>()
const emit = defineEmits<{ change: [value: string | T] }>()
const { t, locale } = useLocale()
const root = ref<HTMLDivElement>()
const unavailable = ref(false)
let instance: ReturnType<typeof mountHtmlEditor<T>> | undefined

function options(): HtmlEditorOptions<T> {
  return { ...props, translate: props.translate ?? t, change: value => emit('change', value) }
}

watch([options, locale], ([next]) => instance?.update(next))
onMounted(async () => {
  try {
    const { mountHtmlEditor } = await import('../shared/htmlEditor.ts')
    if (root.value) instance = mountHtmlEditor(root.value, options())
  } catch {
    unavailable.value = true
  }
})
onUnmounted(() => instance?.destroy())
</script>

<template>
  <div ref="root" class="flint-html-editor" />
  <p v-if="unavailable" role="status" class="flint-field-error">{{ t('This formatted content cannot be opened.') }}</p>
</template>
