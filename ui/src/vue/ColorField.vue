<script setup lang="ts">
import { computed } from 'vue'
import { isValidHexColor, normalizeHexColor } from '../shared/extraFields.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

const props = defineProps<{
  id: string
  modelValue: unknown
  disabled: boolean
  required?: boolean
  errorId?: string
  placeholder?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const { t } = useLocale()
const str = computed(() => typeof props.modelValue === 'string' ? props.modelValue : '')
const pickerValue = computed(() => isValidHexColor(str.value) ? normalizeHexColor(str.value) : '#000000')
</script>

<template>
  <div class="flint-color-field">
    <input type="color" class="flint-color-swatch-input" :disabled="disabled"
           :aria-label="t('Pick color')" :value="pickerValue"
           @input="emit('update:modelValue', normalizeHexColor(($event.currentTarget as HTMLInputElement).value))">
    <input :id="id" type="text" :disabled="disabled" :required="required"
           :aria-invalid="errorId ? true : undefined"
           :aria-describedby="errorId" :placeholder="placeholder || '#1d56b5'"
           maxlength="7" :value="str"
           @input="emit('update:modelValue', normalizeHexColor(($event.currentTarget as HTMLInputElement).value))">
  </div>
</template>
