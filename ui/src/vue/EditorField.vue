<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import { acceptText, textLimit } from '../form/length.ts'
import Tooltip from './Tooltip.vue'
import { computed, ref, watch } from 'vue'
import type { Component } from 'vue'
import registeredFields from 'virtual:flint-fields'

import { choiceValue, emptyRelationValue } from '../shared/choiceSearch.ts'
import { customFieldValue } from '../shared/customField.ts'
import type { ChoiceSource, TagCreation } from '../shared/choiceSearch.ts'
import type { TreeSource } from '../shared/treePicker.ts'
import type { EditorValue, Field, FieldChoice, FieldValue, GalleryState, PendingUpload, QuickCreateForm, RichTextImageOption, RichTextUpload } from '../shared/contracts.ts'
import type { FileRemoval } from '../shared/editor.ts'
import type { SlugControl } from '../shared/slug.ts'
import { currencyInputHint, display, entryValue } from '../shared/list.ts'
import '../shared/fieldFeedback.css'
import { localized } from '../shared/locale.ts'
import { formatJSONDraft, parseJSONDraft, rfc3339ToLocalInput } from '../shared/temporal.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import ChoicePicker from './ChoicePicker.vue'
import TreePicker from './TreePicker.vue'
import Skeleton from './Skeleton.vue'
const TranslationDraft = defineAsyncComponent({ loader: () => import('./TranslationDraft.vue'), loadingComponent: Skeleton, delay: 100 })
const GalleryEditor = defineAsyncComponent({ loader: () => import('./GalleryEditor.vue'), loadingComponent: Skeleton, delay: 100 })
import ResourceFileField from './ResourceFileField.vue'
import HtmlEditor from './HtmlEditor.vue'
import RichTextField from './RichTextField.vue'
import ColorField from './ColorField.vue'
import KeyValueField from './KeyValueField.vue'
import JSONRepeaterField from './JSONRepeaterField.vue'
import TagsField from './TagsField.vue'
import PivotFieldsEditor from './PivotFieldsEditor.vue'
import QuickCreateModal from './QuickCreateModal.vue'
const MarkdownEditor = defineAsyncComponent({ loader: () => import('./MarkdownEditor.vue'), loadingComponent: Skeleton, delay: 100 })
const CodeEditor = defineAsyncComponent({ loader: () => import('./CodeEditor.vue'), loadingComponent: Skeleton, delay: 100 })
const Rating = defineAsyncComponent({ loader: () => import('./Rating.vue'), loadingComponent: Skeleton, delay: 100 })
import { useLocale } from './locale.ts'

const props = defineProps<{
  prefix?: string
  field: Field
  record?: import('../shared/contracts.ts').Values
  slug?: SlugControl
  previewAside?: boolean
  choices?: FieldChoice[]
  allowEmptySelection?: boolean
  searchUrl?: ChoiceSource
  tagCreate?: TagCreation
  treeUrl?: TreeSource
  gallery?: GalleryState
  searchDisabled?: boolean
  images?: RichTextImageOption[]
  videoChoicesUrl?: string
  mediaUpload?: RichTextUpload
  modelValue?: EditorValue
  error?: string
  disabled: boolean
  translation?: import('../shared/assistant.ts').TranslationTarget
  readOnlyFile: boolean
  selectedFile?: string
  upload?: UploadStatus
  pending?: PendingUpload
  savedProcessing?: MediaProcessingStatus
  removal?: FileRemoval
  canProcess?: boolean
  processingRequired?: boolean
  retryProcessing?: () => void
  pivotValues?: Record<string, Record<string, FieldValue>>
  pivotChoices?: Record<string, FieldChoice[]>
  pivotErrors?: Record<string, string>
  quickCreate?: QuickCreateForm
}>()
const emit = defineEmits<{
  'update:modelValue': [value: EditorValue]
  'file': [value?: File, processing?: boolean]
  'retry': []
  'adopt': []
  'toggle-removal': []
  'gallery-saved': [gallery: GalleryState]
  'pivot-change': [itemId: string, pivotKey: string, value: FieldValue]
  'quick-created': [created: { id: string; label: string }]
}>()
const quickCreateOpen = ref(false)
const quickCreateBtn = ref<HTMLButtonElement | null>(null)
const morphTypeDraft = ref('')
const actionFileError = ref('')
const actionFileInput = ref<HTMLInputElement | null>(null)
let actionFileSeq = 0
const morphValue = computed(() => props.field.kind === 'morph_to' && typeof props.modelValue === 'string' ? props.modelValue : '')
const morphDerivedType = computed(() => {
  const idx = morphValue.value.indexOf(':')
  return idx > 0 ? morphValue.value.slice(0, idx) : ''
})
watch(morphDerivedType, next => {
  if (next) morphTypeDraft.value = next
}, { immediate: true })
watch(() => props.field.key, () => {
  morphTypeDraft.value = ''
  actionFileError.value = ''
})
const morphType = computed(() => morphDerivedType.value || morphTypeDraft.value)
const morphTargets = computed(() => props.field.morphTargets ?? [])
const morphOptions = computed(() => props.field.kind === 'morph_to' && props.choices && morphType.value
  ? props.choices.filter(choice => choice.value.startsWith(morphType.value + ':'))
  : [])
const actionFileName = computed(() => {
  const val = props.modelValue
  return val && typeof val === 'object' && !Array.isArray(val) && typeof val.name === 'string' ? val.name : ''
})
function onMorphTypeChange(event: Event) {
  morphTypeDraft.value = (event.currentTarget as HTMLSelectElement).value
  emit('update:modelValue', null)
}
function onActionFileChange(event: Event) {
  actionFileSeq += 1
  const seq = actionFileSeq
  actionFileError.value = ''
  const file = (event.currentTarget as HTMLInputElement).files?.[0]
  if (!file) {
    emit('update:modelValue', null)
    return
  }
  const maxBytes = props.field.actionFile?.maxBytes
  if (maxBytes && file.size > maxBytes) {
    actionFileError.value = t('File exceeds the maximum allowed size.')
    if (actionFileInput.value) actionFileInput.value.value = ''
    emit('update:modelValue', null)
    return
  }
  const reader = new FileReader()
  reader.onload = () => {
    if (seq !== actionFileSeq) return
    const result = typeof reader.result === 'string' ? reader.result : ''
    const comma = result.indexOf(',')
    const dataBase64 = comma >= 0 ? result.slice(comma + 1) : result
    emit('update:modelValue', { name: file.name, contentType: file.type || 'application/octet-stream', dataBase64 })
  }
  reader.onerror = () => {
    if (seq !== actionFileSeq) return
    actionFileError.value = t('Could not read the selected file.')
    if (actionFileInput.value) actionFileInput.value.value = ''
    emit('update:modelValue', null)
  }
  reader.readAsDataURL(file)
}
function clearActionFile() {
  actionFileSeq += 1
  actionFileError.value = ''
  if (actionFileInput.value) actionFileInput.value.value = ''
  emit('update:modelValue', null)
}
function onQuickCreated(created: { id: string; label: string }) {
  quickCreateOpen.value = false
  emit('quick-created', created)
  emit('update:modelValue', created.id)
}
const { locale, t } = useLocale()
const customFields = registeredFields as Record<string, Component>
const options = computed(() => props.choices)
const id = computed(() => (props.prefix ?? '') + 'field-' + props.field.key)
const errorID = computed(() => props.error ? id.value + '-error' : undefined)
const custom = computed(() => props.field.component ? customFields[props.field.component] : undefined)
const hint = computed(() => !custom.value && !props.choices && props.field.kind === 'integer' &&
  currencyInputHint(props.field.currency, locale.value.language))
const rejected = ref(false)
watch([() => props.modelValue, () => props.field.key], () => { rejected.value = false })
const limit = computed(() => textLimit(props.field, props.modelValue, rejected.value, t))
const attributes = computed(() => ({
  placeholder: props.field.translationHint !== undefined
    ? (props.field.translationHint ? t('Original ({lang}): {value}', { lang: props.field.translationInput?.fallbackLocale?.toUpperCase() ?? '', value: props.field.translationHint }) : t('Translation missing'))
    : props.field.placeholder && t(props.field.placeholder),
  id: id.value,
  'aria-invalid': !!props.error || !!limit.value?.over,
  'aria-required': props.field.required,
  'aria-describedby': [limit.value?.visible && id.value + '-limit', props.slug?.preview && id.value + '-slug', hint.value && id.value + '-hint', errorID.value].filter(Boolean).join(' ') || undefined,
  disabled: props.disabled,
}))

const multi = computed(() => props.field.kind === 'multiselect')
const scalarValue = computed(() => Array.isArray(props.modelValue) && props.field.kind !== 'json' ? null : props.modelValue ?? null)
const customValue = computed(() => customFieldValue(props.field.kind, props.modelValue))
const staticSelect = computed(() => props.field.kind === 'select')
const canClearSelection = computed(() => staticSelect.value && !props.field.required && (props.field.nullable || props.allowEmptySelection))
const emptyValue = computed(() => options.value && !staticSelect.value ? emptyRelationValue(options.value) : '')
const jsonText = ref(props.field.kind === 'json' ? formatJSONDraft(props.modelValue) : '')
watch([() => props.field.kind, () => props.modelValue], ([kind, value]) => {
  if (kind !== 'json') return
  if (typeof value === 'string') {
    jsonText.value = value
    return
  }
  const parsed = parseJSONDraft(jsonText.value)
  if (parsed.valid && JSON.stringify(parsed.value) === JSON.stringify(value ?? null)) return
  jsonText.value = formatJSONDraft(value)
})

function updateJSON(event: Event) {
  const input = event.currentTarget
  if (!(input instanceof HTMLTextAreaElement)) return
  jsonText.value = input.value
  emit('update:modelValue', parseJSONDraft(input.value).value)
}

function update(event: Event) {
  const input = event.currentTarget
  if (input instanceof HTMLSelectElement) {
    emit('update:modelValue', input.value === emptyValue.value ? null : input.value)
  } else if (input instanceof HTMLInputElement || input instanceof HTMLTextAreaElement) {
    rejected.value = !acceptText(props.field, props.modelValue, input)
    if (rejected.value) return
    emit('update:modelValue', entryValue(props.field.kind, input))
  }
}
</script>

<template>
  <div class="flint-field" :data-field-invalid="error ? '' : undefined" :data-required="field.required || field.minItems ? '' : undefined"
       :role="readOnlyFile ? 'group' : undefined" :aria-labelledby="readOnlyFile ? id + '-label' : undefined">
    <span v-if="readOnlyFile" class="flint-field-label" :id="id + '-label'">{{ localized(locale.language, field.label, field.labels) }}</span>
    <label v-else :for="id" :id="id + '-label'">{{ localized(locale.language, field.label, field.labels) }}</label>
    <Tooltip v-if="field.tooltip" v-slot="{ id: tipID }" :text="t(field.tooltip)">
      <span tabindex="0" class="flint-field-tip" :aria-label="localized(locale.language, field.label, field.labels)" :aria-describedby="tipID">ⓘ</span>
    </Tooltip>
    <small v-if="limit?.visible" class="flint-length" :data-over="limit.over || rejected || undefined" :id="id + '-limit'" aria-live="polite">
      {{ limit.label }}
    </small>
    <ResourceFileField v-if="field.upload" :preview-aside="previewAside" :id="id" :label="localized(locale.language, field.label, field.labels)"
                       :config="field.upload" :required="field.required" :error-id="errorID" :disabled="disabled" :read-only="readOnlyFile"
                       :current="typeof modelValue === 'string' ? modelValue : undefined" :selected="selectedFile"
                       :pending="pending" @adopt="emit('adopt')"
                       :upload="upload" :saved-processing="savedProcessing" :removal="removal" :can-process="canProcess"
                       :processing-required="processingRequired" :retry-processing="retryProcessing"
                       @select="(file, processing) => emit('file', file, processing)" @retry="emit('retry')"
                       @toggle-removal="emit('toggle-removal')" />
    <component v-else-if="custom" :is="custom" :id="id" :field="field" :choices="choices" :record="record" mode="form" :disabled="disabled"
               :invalid="!!error" :error-id="errorID" :model-value="customValue"
               @update:model-value="emit('update:modelValue', $event)" />
    <Rating v-else-if="field.rating" v-bind="field.rating" :id="id" :label="localized(locale.language, field.label, field.labels)"
            :value="String(modelValue ?? '')" :error-id="errorID" :disabled="disabled" @change="emit('update:modelValue', $event)" />
    <HtmlEditor v-else-if="field.kind === 'html'" :id="id" :label="localized(locale.language, field.label, field.labels)"
                :value="typeof scalarValue === 'string' ? scalarValue : null" :disabled="disabled"
                :required="field.required" :error-id="errorID" @change="emit('update:modelValue', $event)" />
    <RichTextField v-else-if="field.kind === 'richtext'" :id="id"
                   :images="images" :video-choices-url="videoChoicesUrl" :media-upload="mediaUpload" :preset="field.richTextPreset" :value="typeof scalarValue === 'string' ? scalarValue : null"
                   :disabled="disabled" :required="field.required" :error-id="errorID" @change="emit('update:modelValue', $event)" />
    <template v-else-if="field.gallery">
      <GalleryEditor v-if="gallery" :id="id" :label="localized(locale.language, field.label, field.labels)"
                     :gallery="gallery" @saved="emit('gallery-saved', $event)" />
      <p v-else class="flint-field-hint">{{ t('Save this record first to manage gallery items.') }}</p>
    </template>
    <div v-else-if="field.kind === 'morph_to'" class="flint-morph-field">
      <select :id="id + '-type'" :aria-label="`${localized(locale.language, field.label, field.labels)} — ${t('Select type')}`"
              :aria-invalid="!!error || undefined" :aria-describedby="errorID"
              :disabled="disabled" :value="morphType" @change="onMorphTypeChange">
        <option value="">{{ t('Select type') }}</option>
        <option v-for="target in morphTargets" :key="target.type" :value="target.type">{{ localized(locale.language, target.label, target.labels) }}</option>
      </select>
      <ChoicePicker :id="id" :label="localized(locale.language, field.label, field.labels)"
                    :choices="morphOptions" :model-value="morphValue || null"
                    :placeholder="t('Choose an option')" :list-only="false" :multiple="false"
                    :required="field.required" :nullable="!field.required" :disabled="disabled || !morphType"
                    :error-id="errorID" @update:model-value="emit('update:modelValue', typeof $event === 'string' && $event ? $event : null)" />
    </div>
    <div v-else-if="field.kind === 'action_file'" class="flint-action-file">
      <input ref="actionFileInput" v-bind="attributes" type="file" :accept="field.actionFile?.mediaTypes?.join(',')" @change="onActionFileChange">
      <p v-if="actionFileError" class="flint-field-error">{{ actionFileError }}</p>
      <div v-if="actionFileName" class="flint-action-file-meta">
        <span>{{ actionFileName }}</span>
        <button type="button" class="flint-clear" :disabled="disabled" @click="clearActionFile">{{ t('Clear value') }}</button>
      </div>
    </div>
    <TreePicker v-else-if="field.tree" :id="id" :source="treeUrl" :choices="choices"
                :label="localized(locale.language, field.label, field.labels)"
                :model-value="choiceValue(modelValue)" :multiple="field.relationMany" :leaf-only="field.tree.leafOnly"
                :min-items="field.minItems" :max-items="field.maxItems"
                :required="field.required" :nullable="field.nullable" :disabled="disabled" :error-id="errorID"
                @update:model-value="emit('update:modelValue', $event)" />
    <ChoicePicker v-else-if="searchUrl || multi" :id="id" :source="searchUrl" :choices="choices"
                  :placeholder="attributes.placeholder" :tag-create="tagCreate"
                  :list-only="field.choiceMode === 'list' || (multi && !field.relationMany && !field.choiceMode && !searchUrl)"
                  :label="localized(locale.language, field.label, field.labels)" :search-disabled="searchDisabled"
                  :model-value="choiceValue(modelValue)" :multiple="multi" :min-items="field.minItems" :max-items="field.maxItems"
                  :required="field.required" :nullable="field.nullable" :disabled="disabled" :error-id="errorID"
                  @update:model-value="emit('update:modelValue', $event)" />
    <select v-else-if="options" v-bind="attributes" :value="modelValue === null ? emptyValue : String(scalarValue ?? '')" @change="update">
      <option value="" :disabled="!canClearSelection">
        {{ field.placeholder ? t(field.placeholder) : t(canClearSelection ? 'No selection' : 'Choose an option') }}
      </option>
      <option v-if="!staticSelect && field.nullable && !field.required" :value="emptyValue">{{ t('No selection') }}</option>
      <option v-for="choice in options" :key="choice.value" :value="choice.value" :disabled="choice.disabled">{{ choice.label }}</option>
    </select>
    <input v-else-if="field.kind === 'boolean'" v-bind="attributes" type="checkbox" :checked="modelValue === true"
           @change="update">
    <input v-else-if="field.kind === 'date'" v-bind="attributes" type="date"
           :value="typeof modelValue === 'string' ? modelValue : ''" @input="update">
    <input v-else-if="field.kind === 'datetime'" v-bind="attributes" type="datetime-local"
           :value="rfc3339ToLocalInput(modelValue)" @input="update">
    <textarea v-else-if="field.kind === 'json'" v-bind="attributes" class="flint-json-input" spellcheck="false"
              :value="jsonText" @input="updateJSON" />
    <KeyValueField v-else-if="field.kind === 'keyvalue'" :id="id" :field="field" :model-value="modelValue"
                   :disabled="disabled" :error-id="errorID" @update:model-value="emit('update:modelValue', $event)" />
    <ColorField v-else-if="field.kind === 'color'" :id="id" :model-value="modelValue" :disabled="disabled"
                :required="field.required" :error-id="errorID" :placeholder="attributes.placeholder"
                @update:model-value="emit('update:modelValue', $event)" />
    <MarkdownEditor v-else-if="field.kind === 'markdown'" :id="id" :model-value="typeof scalarValue === 'string' ? scalarValue : ''"
                    :disabled="disabled" :required="field.required" :error-id="errorID" :placeholder="attributes.placeholder"
                    @update:model-value="emit('update:modelValue', $event)" />
    <CodeEditor v-else-if="field.kind === 'code'" :id="id" :model-value="typeof scalarValue === 'string' ? scalarValue : ''"
                :language="field.code?.language" :line-numbers="field.code?.lineNumbers ?? true" :rows="field.code?.rows ?? 8"
                :disabled="disabled" :required="field.required" :error-id="errorID" :placeholder="attributes.placeholder"
                @update:model-value="emit('update:modelValue', $event)" />
    <JSONRepeaterField v-else-if="field.kind === 'json_repeater'" :id="id" :field="field" :model-value="modelValue"
                       :disabled="disabled" :error-id="errorID" @update:model-value="emit('update:modelValue', $event)" />
    <TagsField v-else-if="field.kind === 'tags'" :id="id" :field="field" :model-value="modelValue"
               :disabled="disabled" :error-id="errorID" :placeholder="attributes.placeholder"
               @update:model-value="emit('update:modelValue', $event)" />
    <textarea v-else-if="field.kind === 'textarea'" v-bind="attributes" :value="String(modelValue ?? '')"
              @input="update" />
    <input v-else v-bind="attributes" type="text" :value="modelValue == null ? '' : String(modelValue)"
           :inputmode="field.kind === 'integer' ? 'numeric' : field.kind === 'decimal' || field.kind === 'float' ? 'decimal' : undefined" @input="update">
    <p v-if="slug?.preview" class="flint-field-hint" :id="id + '-slug'">{{ slug.preview }}</p>
    <div v-if="slug" class="flint-slug-actions">
      <button v-for="choice in slug.choices" :key="choice.key" class="flint-button flint-button-secondary"
              type="button" :disabled="disabled || !choice.value" :title="choice.value || undefined"
              @click="emit('update:modelValue', choice.value)">{{ choice.label }}</button>
    </div>
    <p v-if="hint" :id="id + '-hint'" class="flint-field-hint">
      <span>{{ hint }}</span>
      <span v-if="/^-?\d+$/.test(String(modelValue))" class="flint-money-preview">{{ display(modelValue, locale.language, field.currency) }}</span>
    </p>
    <button v-if="!field.rating && !field.upload && !field.gallery && !field.tree && field.kind !== 'action_file' && field.kind !== 'morph_to' && !choices && field.nullable && !field.required && modelValue != null" class="flint-clear" type="button"
            :disabled="disabled" @click="emit('update:modelValue', null)">{{ t('Clear value') }}</button>
    <TranslationDraft v-if="translation && !disabled" :key="translation.key" :target="translation"
                      :max-length="field.maxLength" @accept="emit('update:modelValue', $event)" />
    <div v-if="quickCreate && !disabled" class="flint-quick-create-row">
      <button
        ref="quickCreateBtn"
        type="button"
        class="flint-button flint-button-secondary flint-quick-create-btn"
        :data-quick-create-trigger="field.key"
        @click="quickCreateOpen = true"
      >
        + {{ t('Create') }}
      </button>
      <QuickCreateModal
        v-if="quickCreateOpen"
        :form="quickCreate"
        :trigger="quickCreateBtn"
        @close="quickCreateOpen = false"
        @created="onQuickCreated"
      />
    </div>
    <PivotFieldsEditor
      v-if="field.relationMany && field.pivotFields?.length && Array.isArray(modelValue) && modelValue.length > 0"
      :id="id"
      :field-key="field.key"
      :pivot-fields="field.pivotFields"
      :selected-ids="modelValue.map(String)"
      :choices="choices"
      :pivot-choices="pivotChoices"
      :values="pivotValues"
      :errors="pivotErrors"
      :disabled="disabled"
      @change="(itemId, pivotKey, val) => emit('pivot-change', itemId, pivotKey, val)"
    />
    <p v-if="error" :id="errorID" class="flint-field-error">{{ error }}</p>
  </div>
</template>
