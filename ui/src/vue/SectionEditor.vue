<script setup lang="ts">
import { computed, ref, toRef, useId, watch } from 'vue'

import type { Field, SectionDescriptor, SectionForm, SectionResult } from '../shared/contracts.ts'
import { notify } from '../shared/feedback.ts'
import { localized } from '../shared/locale.ts'
import type { StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import { sectionView, type SectionFieldSpec } from '../shared/sectionFields.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import Alert from './Alert.vue'
import Button from './Button.vue'
import ColorField from './ColorField.vue'
import EditorField from './EditorField.vue'
import InlineSection from './InlineSection.vue'
import FormField from './FormField.vue'
import KeyValueField from './KeyValueField.vue'
import SectionConflict from './SectionConflict.vue'
import TagsField from './TagsField.vue'
import { useDraftGuard, useSectionEditor } from './composables.ts'
import { useLocale } from './locale.ts'

const props = withDefaults(defineProps<{
  section: SectionDescriptor | SectionForm
  /** Required for a plain SectionDescriptor. Overrides SectionForm controls. */
  fields?: readonly SectionFieldSpec[]
  /** Use the host's write callback in place of the default HTTP request. */
  save?: StandaloneSectionOptions['save']
  saveLabel?: string
  savedMessage?: string
  useCurrentLabel?: string
  keepDraftLabel?: string
  stoppedMessage?: string
}>(), {
  savedMessage: 'Section saved.',
})

const emit = defineEmits<{
  saved: [section: SectionDescriptor, result: SectionResult]
  rebased: [section: SectionDescriptor]
}>()
const { locale, t } = useLocale()
const baseId = useId()

const { state, setValue, save, resolveConflict, sync } = useSectionEditor(toRef(props, 'section'), {
  get save() { return props.save },
  stoppedMessage: props.stoppedMessage,
  onRebased: latest => emit('rebased', latest),
  onSaved: (latest, result) => {
    if (props.savedMessage) notify({ type: 'success', message: t(props.savedMessage) })
    emit('saved', latest, result)
  },
})

useDraftGuard(() => state.value.dirty || state.value.saving)
const form = ref<HTMLFormElement>()
watch(() => state.value.validation, validation => {
  if (validation) focusFirstInvalid(form.value)
}, { flush: 'post' })
const view = computed(() => sectionView(state.value, locale.value.language, props.fields))

function manualKind(field: SectionFieldSpec) {
  return field.kind ?? (field.type === 'checkbox' ? 'checkbox' : field.type === 'date' ? 'date' : field.type === 'color' ? 'color' : 'text')
}

function manualFieldStub(field: SectionFieldSpec): Field {
  return {
    key: field.key, label: field.label, labels: field.labels, kind: manualKind(field),
    read: true, create: true, update: true, nullable: !field.required, required: !!field.required, filter: false,
  }
}
</script>

<template>
  <form ref="form" class="flint-panel flint-form" @submit.prevent="save">
    <component :is="view.inline ? InlineSection : 'div'" v-bind="view.inline ?? { style: 'display: contents' }"
               v-on="view.inline ? { change: setValue, save, cancel: () => sync(state.conflict ?? state.section) } : {}">
    <EditorField v-for="{ field, value, error, choices, searchUrl, disabled } in view.automatic" :key="field.key"
      :prefix="baseId + '-'" :field="field" :choices="choices" :model-value="value" :error="error"
      :disabled="disabled" :search-url="searchUrl" :read-only-file="false" @update:model-value="setValue(field.key, $event)" />
    <FormField
      v-for="{ field, label, value, error } in view.manual"
      :key="field.key"
      :id="`${baseId}-${field.key}`"
      :label="label"
      :error="error"
      :required="field.required"
    >
      <textarea
        v-if="manualKind(field) === 'textarea'"
        :id="`${baseId}-${field.key}`"
        :rows="field.rows ?? 4"
        :value="String(value ?? '')"
        :placeholder="field.placeholder"
        :readonly="state.stopped"
        :aria-invalid="!!error || undefined"
        :aria-describedby="error ? `${baseId}-${field.key}-error` : undefined"
        @input="setValue(field.key, ($event.target as HTMLTextAreaElement).value)"
      />
      <select
        v-else-if="manualKind(field) === 'select'"
        :id="`${baseId}-${field.key}`"
        :value="String(value ?? '')"
        :disabled="state.stopped"
        :aria-invalid="!!error || undefined"
        :aria-describedby="error ? `${baseId}-${field.key}-error` : undefined"
        @change="setValue(field.key, ($event.target as HTMLSelectElement).value)"
      >
        <option v-if="!field.required || !value" value="" :disabled="!!field.required">{{ field.placeholder ?? t('Choose an option') }}</option>
        <option v-for="opt in field.options ?? []" :key="opt.value" :value="opt.value" :disabled="opt.disabled">
          {{ localized(locale.language, opt.label, opt.labels) }}
        </option>
      </select>
      <input
        v-else-if="manualKind(field) === 'checkbox' || manualKind(field) === 'boolean'"
        :id="`${baseId}-${field.key}`"
        type="checkbox"
        :checked="value === true"
        :disabled="state.stopped"
        :aria-invalid="!!error || undefined"
        :aria-describedby="error ? `${baseId}-${field.key}-error` : undefined"
        @change="setValue(field.key, ($event.target as HTMLInputElement).checked)"
      >
      <ColorField
        v-else-if="manualKind(field) === 'color'"
        :id="`${baseId}-${field.key}`"
        :model-value="value"
        :disabled="state.stopped"
        :required="field.required"
        :error-id="error ? `${baseId}-${field.key}-error` : undefined"
        :placeholder="field.placeholder"
        @update:model-value="setValue(field.key, $event)"
      />
      <TagsField
        v-else-if="manualKind(field) === 'tags'"
        :id="`${baseId}-${field.key}`"
        :field="manualFieldStub(field)"
        :model-value="value"
        :disabled="state.stopped"
        :error-id="error ? `${baseId}-${field.key}-error` : undefined"
        :placeholder="field.placeholder"
        @update:model-value="setValue(field.key, $event)"
      />
      <KeyValueField
        v-else-if="manualKind(field) === 'keyvalue'"
        :id="`${baseId}-${field.key}`"
        :field="manualFieldStub(field)"
        :model-value="value"
        :disabled="state.stopped"
        :error-id="error ? `${baseId}-${field.key}-error` : undefined"
        @update:model-value="setValue(field.key, $event)"
      />
      <input
        v-else
        :id="`${baseId}-${field.key}`"
        :type="manualKind(field) === 'date' ? 'date' : field.type ?? 'text'"
        :value="String(value ?? '')"
        :placeholder="field.placeholder"
        :readonly="state.stopped"
        :aria-invalid="!!error || undefined"
        :aria-describedby="error ? `${baseId}-${field.key}-error` : undefined"
        @input="setValue(field.key, ($event.target as HTMLInputElement).value)"
      >
    </FormField>
    <Alert v-if="view.generalError" tone="error">{{ t(view.generalError) }}</Alert>
    <div v-if="view.conflict" class="flint-section-actions">
      <SectionConflict :rows="view.conflict" :use-current-label="useCurrentLabel" :keep-draft-label="keepDraftLabel"
                       @resolve="resolveConflict" />
    </div>
    <footer class="flint-actions">
      <Button type="submit" :disabled="!state.canSave" :loading="state.saving">
        {{ saveLabel ?? t('Save') }}
      </Button>
    </footer>
    </component>
  </form>
</template>
