<script setup lang="ts">
import { computed } from 'vue'
import type { Field, RichTextImageOption, RichTextUpload } from '../shared/contracts.ts'
import RichTextField from './RichTextField.vue'

const props = withDefaults(defineProps<{
  id: string
  modelValue?: string | null
  value?: string | null
  disabled?: boolean
  required?: boolean
  errorId?: string
  images?: RichTextImageOption[]
  videoChoicesUrl?: string
  mediaUpload?: RichTextUpload
  preset?: Field['richTextPreset']
}>(), {
  disabled: false,
  required: false,
})

const emit = defineEmits<{ 'update:modelValue': [value: string]; change: [value: string] }>()
const current = computed(() => props.modelValue ?? props.value)

function onChange(next: string) {
  emit('update:modelValue', next)
  emit('change', next)
}
</script>

<template>
  <RichTextField
    :id="id"
    :value="current"
    :disabled="disabled"
    :required="required"
    :error-id="errorId"
    :images="images"
    :video-choices-url="videoChoicesUrl"
    :media-upload="mediaUpload"
    :preset="preset"
    @change="onChange"
  />
</template>
