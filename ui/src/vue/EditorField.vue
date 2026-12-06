<script setup lang="ts">
import { computed } from 'vue'
import type { Component } from 'vue'
import registeredFields from 'virtual:flint-fields'

import type { Field, FieldChoice, FieldValue } from '../shared/contracts.ts'
import { entryValue } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{
  field: Field
  choices?: FieldChoice[]
  modelValue?: FieldValue
  error?: string
  disabled: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: FieldValue] }>()
const { locale, t } = useLocale()
const customFields = registeredFields as Record<string, Component>
const id = computed(() => 'field-' + props.field.key)
const errorID = computed(() => props.error ? id.value + '-error' : undefined)
const custom = computed(() => props.field.component ? customFields[props.field.component] : undefined)
const attributes = computed(() => ({
  id: id.value,
  'aria-invalid': !!props.error,
  'aria-required': props.field.required,
  'aria-describedby': errorID.value,
  disabled: props.disabled,
}))

function update(event: Event) {
  const input = event.currentTarget
  if (input instanceof HTMLSelectElement) {
    emit('update:modelValue', input.value === 'none' ? null : input.value)
  } else if (input instanceof HTMLInputElement || input instanceof HTMLTextAreaElement) {
    emit('update:modelValue', entryValue(props.field.kind, input))
  }
}
</script>

<template>
  <div class="flint-field" :data-field-invalid="error ? '' : undefined">
    <label :for="id">{{ localized(locale.language, field.label, field.labels) }}</label>
    <component v-if="custom" :is="custom" :id="id" :field="field" :disabled="disabled"
               :invalid="!!error" :error-id="errorID" :model-value="modelValue ?? null"
               @update:model-value="emit('update:modelValue', $event)" />
    <select v-else-if="choices" v-bind="attributes" :value="modelValue === null ? 'none' : String(modelValue ?? '')" @change="update">
      <option value="" disabled>{{ t('Choose an option') }}</option>
      <option v-if="field.nullable && !field.required" value="none">{{ t('No selection') }}</option>
      <option v-for="choice in choices" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
    </select>
    <input v-else-if="field.kind === 'boolean'" v-bind="attributes" type="checkbox" :checked="modelValue === true"
           @change="update">
    <textarea v-else-if="field.kind === 'textarea'" v-bind="attributes" :value="String(modelValue ?? '')"
              @input="update" />
    <input v-else v-bind="attributes" type="text" :value="String(modelValue ?? '')"
           :inputmode="field.kind === 'integer' ? 'numeric' : undefined" @input="update">
    <button v-if="!choices && field.nullable && !field.required && modelValue != null" class="flint-clear" type="button"
            :disabled="disabled" @click="emit('update:modelValue', null)">{{ t('Clear value') }}</button>
    <p v-if="error" :id="errorID" class="flint-field-error">{{ error }}</p>
  </div>
</template>
