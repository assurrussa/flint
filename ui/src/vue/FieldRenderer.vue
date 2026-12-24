<script setup lang="ts">
import { computed, useId } from 'vue'

import type { ChoiceSource } from '../shared/choiceSearch.ts'
import type { EditorValue, Field, FieldChoice, Values } from '../shared/contracts.ts'
import EditorField from './EditorField.vue'

const props = withDefaults(defineProps<{
  field: Field
  modelValue?: EditorValue
  choices?: FieldChoice[]
  searchUrl?: ChoiceSource
  record?: Values
  error?: string
  disabled?: boolean
  allowEmptySelection?: boolean
  prefix?: string
}>(), {
  disabled: false,
  allowEmptySelection: true,
})

const emit = defineEmits<{ 'update:modelValue': [value: EditorValue] }>()
const autoPrefix = useId()
const resolvedPrefix = computed(() => props.prefix ?? `${autoPrefix}-`)
</script>

<template>
  <EditorField
    :prefix="resolvedPrefix"
    :field="field"
    :record="record"
    :preview-aside="false"
    :choices="choices"
    :allow-empty-selection="allowEmptySelection"
    :search-url="searchUrl"
    :model-value="modelValue"
    :error="error"
    :disabled="disabled"
    :read-only-file="false"
    @update:model-value="emit('update:modelValue', $event)"
  />
</template>
