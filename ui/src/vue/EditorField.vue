<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Component } from 'vue'
import registeredFields from 'virtual:flint-fields'

import type { EditorValue, Field, FieldChoice, RichTextImageOption } from '../shared/contracts.ts'
import { choiceResults, scheduleChoiceSearch } from '../shared/choiceSearch.ts'
import type { FileRemoval } from '../shared/editor.ts'
import { entryValue } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import type { UploadStatus } from '../shared/tusUpload.ts'
import RichTextField from './RichTextField.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{
  field: Field
  choices?: FieldChoice[]
  searchUrl?: string
  images?: RichTextImageOption[]
  modelValue?: EditorValue
  error?: string
  disabled: boolean
  upload?: UploadStatus
  removal?: FileRemoval
}>()
const emit = defineEmits<{ 'update:modelValue': [value: EditorValue], 'file': [value?: File], 'retry': [], 'toggle-removal': [] }>()
const { locale, t } = useLocale()
const customFields = registeredFields as Record<string, Component>
const term = ref('')
const fileInput = ref<HTMLInputElement>()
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

function selectFile(event: Event) {
  if (event.currentTarget instanceof HTMLInputElement) emit('file', event.currentTarget.files?.[0])
}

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
    <label :for="id" :id="id + '-label'">{{ localized(locale.language, field.label, field.labels) }}</label>
    <template v-if="searchUrl">
      <input v-model="term" type="search" maxlength="100" :disabled="disabled"
             :aria-label="t('Search options')" :placeholder="t('Search options')" @keydown.enter.prevent />
      <p v-if="failed" role="status">{{ t('Could not search options.') }}</p>
    </template>
    <input v-if="field.upload" ref="fileInput" v-bind="attributes" type="file" :accept="field.upload.mediaTypes.join(',')" @change="selectFile">
    <component v-else-if="custom" :is="custom" :id="id" :field="field" :disabled="disabled"
               :invalid="!!error" :error-id="errorID" :model-value="customValue"
               @update:model-value="emit('update:modelValue', $event)" />
    <RichTextField v-else-if="field.kind === 'richtext'" :id="id"
                   :images="images" :value="typeof scalarValue === 'string' ? scalarValue : null"
                   :disabled="disabled" :required="field.required" :error-id="errorID" @change="emit('update:modelValue', $event)" />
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
    <div v-if="upload" role="status">
      <progress v-if="upload.step === 'uploading'" max="100" :value="upload.percent" :aria-label="t('Uploading file')" />
      <span v-else-if="upload.step === 'finalizing'">{{ t('Finalizing file') }}</span>
      <span v-else-if="upload.step === 'ready'">{{ t('File ready to save') }}</span>
      <button v-else type="button" :disabled="disabled" @click="emit('retry')">{{ t('Retry upload') }}</button>
      <button type="button" :disabled="disabled" @click="() => { if (fileInput) fileInput.value = ''; emit('file') }">
        {{ t('Discard upload') }}
      </button>
    </div>
    <template v-if="field.upload && typeof modelValue === 'string' && modelValue">
      <img v-if="field.upload.preview === 'image'" :src="modelValue" class="flint-file-preview" :alt="localized(locale.language, field.label, field.labels)">
      <video v-else-if="field.upload.preview === 'video'" controls preload="metadata" class="flint-file-preview" :src="modelValue" />
      <audio v-else-if="field.upload.preview === 'audio'" controls preload="metadata" class="flint-file-preview" :src="modelValue" />
      <a v-else :href="modelValue">{{ t('Download') }}</a>
    </template>
    <div v-if="removal">
      <span v-if="removal === 'staged'" role="status">{{ t('File will be removed when you save.') }}</span>
      <button class="flint-clear" type="button" :disabled="disabled" @click="emit('toggle-removal')">
        {{ t(removal === 'staged' ? 'Undo removal' : 'Remove file') }}
      </button>
    </div>
    <button v-if="!field.upload && !choices && field.nullable && !field.required && modelValue != null" class="flint-clear" type="button"
            :disabled="disabled" @click="emit('update:modelValue', null)">{{ t('Clear value') }}</button>
    <p v-if="error" :id="errorID" class="flint-field-error">{{ error }}</p>
  </div>
</template>
