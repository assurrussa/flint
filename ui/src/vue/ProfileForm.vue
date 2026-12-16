<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import type {
  ProfileField,
  ProfileFormDescriptor,
  ProfileSection,
  ProfileValue,
  ProfileValues,
} from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import {
  effectiveProfileKind,
  formatProfileValue,
  groupProfileFields,
  normalizeProfileDraftValue,
} from '../shared/profileForm.ts'
import { csrfToken } from '../shared/request.ts'
import '../shared/profileForm.css'
import FormField from './FormField.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{
  nativeForm?: ProfileFormDescriptor
  fields?: ProfileField[]
  sections?: ProfileSection[]
  values?: ProfileValues
  errors?: Record<string, string>
  readOnlyKeys?: string[]
  editableKeys?: string[]
  readOnlyValues?: ProfileValues
  disabled?: boolean
  idPrefix?: string
  formClassName?: string
}>()

const emit = defineEmits<{
  change: [key: string, value: ProfileValue]
  submit: []
}>()

const { locale, t } = useLocale()
const isNative = computed(() => !!props.nativeForm)

const nativeDraft = ref<ProfileValues>({})
watch(
  () => props.nativeForm,
  form => {
    if (!form) {
      nativeDraft.value = {}
      return
    }
    nativeDraft.value = Object.fromEntries(form.fields.map(f => [f.key, normalizeProfileDraftValue(f, f.value)]))
  },
  { immediate: true },
)

const fields = computed(() => props.nativeForm?.fields ?? props.fields ?? [])
const sections = computed(() => props.nativeForm?.sections ?? props.sections)
const fieldMap = computed(() => new Map(fields.value.map(f => [f.key, f])))

const activeValues = computed<ProfileValues>(() => (isNative.value ? nativeDraft.value : (props.values ?? {})))
const activeErrors = computed<Record<string, string>>(() => {
  if (props.nativeForm) {
    const map: Record<string, string> = {}
    for (const f of props.nativeForm.fields) {
      if (f.error) map[f.key] = f.error
    }
    return map
  }
  return props.errors ?? {}
})

const editableSet = computed(() => {
  if (isNative.value) return new Set(fields.value.map(f => f.key))
  if (props.editableKeys) return new Set(props.editableKeys)
  return new Set(fields.value.map(f => f.key))
})

const grouped = computed(() => groupProfileFields(fields.value, sections.value, editableSet.value))
const prefix = computed(() => props.idPrefix ?? (isNative.value ? 'profile-field-' : 'profile-'))
const roKeys = computed(() => props.readOnlyKeys ?? [])
const roValues = computed(() => props.readOnlyValues ?? activeValues.value)

function fieldValue(field: ProfileField): ProfileValue {
  return normalizeProfileDraftValue(field, activeValues.value[field.key])
}

function updateField(key: string, value: ProfileValue) {
  if (isNative.value) {
    nativeDraft.value = { ...nativeDraft.value, [key]: value }
    return
  }
  emit('change', key, value)
}

function onFormSubmit(event: Event) {
  if (isNative.value) return
  event.preventDefault()
  emit('submit')
}
</script>

<template>
  <form
    v-if="isNative && nativeForm"
    :class="formClassName ?? 'flint-account-form flint-profile-edit'"
    :action="nativeForm.url"
    method="post"
  >
    <input name="_token" type="hidden" :value="csrfToken()">
    <div class="flint-profile-sections">
      <template v-for="(section, idx) in grouped" :key="section.key || `sec-${idx}`">
        <fieldset v-if="section.key" class="flint-profile-section" :data-profile-section="section.key">
          <legend>{{ localized(locale.language, section.title, section.titles) }}</legend>
          <p v-if="section.description" class="flint-profile-section-desc">
            {{ localized(locale.language, section.description, section.descriptions) }}
          </p>
          <FormField
            v-for="field in section.fields"
            :key="field.key"
            :id="prefix + field.key"
            :label="localized(locale.language, field.label, field.labels)"
            :required="field.required"
            :hint="field.help ? localized(locale.language, field.help, field.helps) : undefined"
            :error="activeErrors[field.key]"
          >
            <textarea
              v-if="effectiveProfileKind(field) === 'textarea'"
              :id="prefix + field.key"
              :name="field.key"
              :rows="field.rows || 3"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLTextAreaElement).value)"
            />
            <select
              v-else-if="effectiveProfileKind(field) === 'select'"
              :id="prefix + field.key"
              :name="field.key"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @change="updateField(field.key, ($event.target as HTMLSelectElement).value)"
            >
              <option v-if="!field.required" value="">{{ t('Select an option') }}</option>
              <option v-for="opt in field.options ?? []" :key="opt.value" :value="opt.value">
                {{ localized(locale.language, opt.label, opt.labels) }}
              </option>
            </select>
            <span v-else-if="effectiveProfileKind(field) === 'boolean'" class="flint-profile-checkbox">
              <input type="hidden" :name="field.key" value="false">
              <input
                :id="prefix + field.key"
                :name="field.key"
                type="checkbox"
                value="true"
                :required="field.required"
                :disabled="disabled"
                :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
                :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
                :checked="fieldValue(field) === true"
                @change="updateField(field.key, ($event.target as HTMLInputElement).checked)"
              >
            </span>
            <input
              v-else-if="effectiveProfileKind(field) === 'date'"
              :id="prefix + field.key"
              :name="field.key"
              type="date"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
            <input
              v-else
              :id="prefix + field.key"
              :name="field.key"
              type="text"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :autocomplete="field.key === 'name' ? 'name' : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
          </FormField>
        </fieldset>
        <div v-else class="flint-profile-sections">
          <FormField
            v-for="field in section.fields"
            :key="field.key"
            :id="prefix + field.key"
            :label="localized(locale.language, field.label, field.labels)"
            :required="field.required"
            :hint="field.help ? localized(locale.language, field.help, field.helps) : undefined"
            :error="activeErrors[field.key]"
          >
            <textarea
              v-if="effectiveProfileKind(field) === 'textarea'"
              :id="prefix + field.key"
              :name="field.key"
              :rows="field.rows || 3"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLTextAreaElement).value)"
            />
            <select
              v-else-if="effectiveProfileKind(field) === 'select'"
              :id="prefix + field.key"
              :name="field.key"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @change="updateField(field.key, ($event.target as HTMLSelectElement).value)"
            >
              <option v-if="!field.required" value="">{{ t('Select an option') }}</option>
              <option v-for="opt in field.options ?? []" :key="opt.value" :value="opt.value">
                {{ localized(locale.language, opt.label, opt.labels) }}
              </option>
            </select>
            <span v-else-if="effectiveProfileKind(field) === 'boolean'" class="flint-profile-checkbox">
              <input type="hidden" :name="field.key" value="false">
              <input
                :id="prefix + field.key"
                :name="field.key"
                type="checkbox"
                value="true"
                :required="field.required"
                :disabled="disabled"
                :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
                :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
                :checked="fieldValue(field) === true"
                @change="updateField(field.key, ($event.target as HTMLInputElement).checked)"
              >
            </span>
            <input
              v-else-if="effectiveProfileKind(field) === 'date'"
              :id="prefix + field.key"
              :name="field.key"
              type="date"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
            <input
              v-else
              :id="prefix + field.key"
              :name="field.key"
              type="text"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :autocomplete="field.key === 'name' ? 'name' : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
          </FormField>
        </div>
      </template>
    </div>
    <slot />
    <button type="submit" class="flint-button">{{ t('Save profile') }}</button>
  </form>

  <form
    v-else
    :class="formClassName ?? 'flint-staff-form'"
    @submit="onFormSubmit"
  >
    <dl v-if="roKeys.length" class="flint-staff-readonly-list">
      <div v-for="key in roKeys" :key="key">
        <dt v-if="fieldMap.get(key)">{{ localized(locale.language, fieldMap.get(key)!.label, fieldMap.get(key)!.labels) }}</dt>
        <dd v-if="fieldMap.get(key)">{{ formatProfileValue(fieldMap.get(key)!, roValues[key], locale.language) }}</dd>
      </div>
    </dl>
    <div class="flint-profile-sections">
      <template v-for="(section, idx) in grouped" :key="section.key || `sec-${idx}`">
        <fieldset v-if="section.key" class="flint-profile-section" :data-profile-section="section.key">
          <legend>{{ localized(locale.language, section.title, section.titles) }}</legend>
          <p v-if="section.description" class="flint-profile-section-desc">
            {{ localized(locale.language, section.description, section.descriptions) }}
          </p>
          <FormField
            v-for="field in section.fields"
            :key="field.key"
            :id="prefix + field.key"
            :label="localized(locale.language, field.label, field.labels)"
            :required="field.required"
            :hint="field.help ? localized(locale.language, field.help, field.helps) : undefined"
            :error="activeErrors[field.key]"
          >
            <textarea
              v-if="effectiveProfileKind(field) === 'textarea'"
              :id="prefix + field.key"
              :rows="field.rows || 3"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLTextAreaElement).value)"
            />
            <select
              v-else-if="effectiveProfileKind(field) === 'select'"
              :id="prefix + field.key"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @change="updateField(field.key, ($event.target as HTMLSelectElement).value)"
            >
              <option v-if="!field.required" value="">{{ t('Select an option') }}</option>
              <option v-for="opt in field.options ?? []" :key="opt.value" :value="opt.value">
                {{ localized(locale.language, opt.label, opt.labels) }}
              </option>
            </select>
            <span v-else-if="effectiveProfileKind(field) === 'boolean'" class="flint-profile-checkbox">
              <input
                :id="prefix + field.key"
                type="checkbox"
                :required="field.required"
                :disabled="disabled"
                :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
                :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
                :checked="fieldValue(field) === true"
                @change="updateField(field.key, ($event.target as HTMLInputElement).checked)"
              >
            </span>
            <input
              v-else-if="effectiveProfileKind(field) === 'date'"
              :id="prefix + field.key"
              type="date"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
            <input
              v-else
              :id="prefix + field.key"
              type="text"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
          </FormField>
        </fieldset>
        <div v-else class="flint-profile-sections">
          <FormField
            v-for="field in section.fields"
            :key="field.key"
            :id="prefix + field.key"
            :label="localized(locale.language, field.label, field.labels)"
            :required="field.required"
            :hint="field.help ? localized(locale.language, field.help, field.helps) : undefined"
            :error="activeErrors[field.key]"
          >
            <textarea
              v-if="effectiveProfileKind(field) === 'textarea'"
              :id="prefix + field.key"
              :rows="field.rows || 3"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLTextAreaElement).value)"
            />
            <select
              v-else-if="effectiveProfileKind(field) === 'select'"
              :id="prefix + field.key"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @change="updateField(field.key, ($event.target as HTMLSelectElement).value)"
            >
              <option v-if="!field.required" value="">{{ t('Select an option') }}</option>
              <option v-for="opt in field.options ?? []" :key="opt.value" :value="opt.value">
                {{ localized(locale.language, opt.label, opt.labels) }}
              </option>
            </select>
            <span v-else-if="effectiveProfileKind(field) === 'boolean'" class="flint-profile-checkbox">
              <input
                :id="prefix + field.key"
                type="checkbox"
                :required="field.required"
                :disabled="disabled"
                :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
                :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
                :checked="fieldValue(field) === true"
                @change="updateField(field.key, ($event.target as HTMLInputElement).checked)"
              >
            </span>
            <input
              v-else-if="effectiveProfileKind(field) === 'date'"
              :id="prefix + field.key"
              type="date"
              :required="field.required"
              :disabled="disabled"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
            <input
              v-else
              :id="prefix + field.key"
              type="text"
              :required="field.required"
              :disabled="disabled"
              :placeholder="field.placeholder ? localized(locale.language, field.placeholder, field.placeholders) : undefined"
              :aria-invalid="activeErrors[field.key] ? 'true' : undefined"
              :aria-describedby="activeErrors[field.key] ? prefix + field.key + '-error' : undefined"
              :value="String(fieldValue(field) ?? '')"
              @input="updateField(field.key, ($event.target as HTMLInputElement).value)"
            >
          </FormField>
        </div>
      </template>
    </div>
    <slot />
  </form>
</template>
