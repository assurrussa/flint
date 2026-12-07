<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Component } from 'vue'
import registeredFields from 'virtual:flint-fields'

import type { EditorValue, Field, FieldChoice } from '../shared/contracts.ts'
import { choiceResults, scheduleChoiceSearch } from '../shared/choiceSearch.ts'
import { entryValue } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{
  field: Field
  choices?: FieldChoice[]
  searchUrl?: string
  modelValue?: EditorValue
  error?: string
  disabled: boolean
}>()
const emit = defineEmits<{ 'update:modelValue': [value: EditorValue] }>()
const { locale, t } = useLocale()
const customFields = registeredFields as Record<string, Component>
const term = ref('')
const remote = ref<FieldChoice[]>()
const selected = ref<FieldChoice>()
const failed = ref(false)
const options = computed(() => choiceResults(term.value.trim() ? remote.value ?? [] : props.choices,
  props.choices, selected.value, props.modelValue))
watch([() => props.searchUrl, term], ([url, query], _previous, cleanup) => {
  remote.value = undefined
  failed.value = false
  if (!url || !query.trim()) return
  cleanup(scheduleChoiceSearch(url, query, value => { remote.value = value }, () => {
    remote.value = []
    failed.value = true
  }))
})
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

const multiValue = computed({
  get: () => Array.isArray(props.modelValue) ? props.modelValue : [],
  set: (values: string[]) => emit('update:modelValue', values),
})
const scalarValue = computed(() => Array.isArray(props.modelValue) ? null : props.modelValue ?? null)
const customValue = computed(() => scalarValue.value)
const staticSelect = computed(() => props.field.kind === 'select')

function update(event: Event) {
  const input = event.currentTarget
  if (input instanceof HTMLSelectElement) {
    if (props.searchUrl) selected.value = options.value?.find(option => option.value === input.value)
    emit('update:modelValue', input.value === (staticSelect.value ? '' : 'none') ? null : input.value)
  } else if (input instanceof HTMLInputElement || input instanceof HTMLTextAreaElement) {
    emit('update:modelValue', entryValue(props.field.kind, input))
  }
}
</script>

<template>
  <div class="flint-field" :data-field-invalid="error ? '' : undefined">
    <label :for="id">{{ localized(locale.language, field.label, field.labels) }}</label>
    <template v-if="searchUrl">
      <input v-model="term" type="search" maxlength="100" :disabled="disabled"
             :aria-label="t('Search options')" :placeholder="t('Search options')" @keydown.enter.prevent />
      <p v-if="failed" role="status">{{ t('Could not search options.') }}</p>
    </template>
    <component v-if="custom" :is="custom" :id="id" :field="field" :disabled="disabled"
               :invalid="!!error" :error-id="errorID" :model-value="customValue"
               @update:model-value="emit('update:modelValue', $event)" />
    <select v-else-if="options && field.kind === 'multiselect'" v-model="multiValue" v-bind="attributes" multiple>
      <option v-for="choice in options" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
    </select>
    <select v-else-if="options" v-bind="attributes" :value="scalarValue === null && modelValue === null && !staticSelect ? 'none' : String(scalarValue ?? '')" @change="update">
      <option value="" :disabled="!staticSelect || !field.nullable || field.required">
        {{ t(staticSelect && field.nullable && !field.required ? 'No selection' : 'Choose an option') }}
      </option>
      <option v-if="!staticSelect && field.nullable && !field.required" value="none">{{ t('No selection') }}</option>
      <option v-for="choice in options" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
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
