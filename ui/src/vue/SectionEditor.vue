<script setup lang="ts">
import { computed, ref, toRef, useId, watch } from 'vue'

import type { SectionDescriptor, SectionForm, SectionResult } from '../shared/contracts.ts'
import { notify } from '../shared/feedback.ts'
import { sectionView, type SectionFieldSpec } from '../shared/sectionFields.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import Alert from './Alert.vue'
import Button from './Button.vue'
import EditorField from './EditorField.vue'
import FormField from './FormField.vue'
import { useDraftGuard, useSectionEditor } from './composables.ts'
import { useLocale } from './locale.ts'

const props = withDefaults(defineProps<{
  section: SectionDescriptor | SectionForm
  /** Required for a plain SectionDescriptor. Overrides SectionForm controls. */
  fields?: readonly SectionFieldSpec[]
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

const { state, setValue, save, resolveConflict } = useSectionEditor(toRef(props, 'section'), {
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
</script>

<template>
  <form ref="form" class="flint-panel flint-form" @submit.prevent="save">
    <EditorField v-for="{ field, value, error, choices } in view.automatic" :key="field.key"
      :prefix="baseId + '-'" :field="field" :choices="choices" :model-value="value" :error="error"
      :disabled="state.stopped" :read-only-file="false" @update:model-value="setValue(field.key, $event)" />
    <FormField
      v-for="{ field, label, value, error } in view.manual"
      :key="field.key"
      :id="`${baseId}-${field.key}`"
      :label="label"
      :error="error"
      :required="field.required"
    >
      <input
        :id="`${baseId}-${field.key}`"
        :type="field.type ?? 'text'"
        :value="String(value ?? '')"
        :placeholder="field.placeholder"
        :readonly="state.stopped"
        :aria-invalid="!!error || undefined"
        :aria-describedby="error ? `${baseId}-${field.key}-error` : undefined"
        @input="setValue(field.key, ($event.target as HTMLInputElement).value)"
      >
    </FormField>
    <Alert v-if="view.generalError" tone="error">{{ t(view.generalError) }}</Alert>
    <Alert v-if="state.conflict" tone="warning" :title="t('Section changed')">
      <template #actions>
        <Button variant="secondary" @click="resolveConflict(false)">
          {{ useCurrentLabel ?? t('Use current values') }}
        </Button>
        <Button @click="resolveConflict(true)">
          {{ keepDraftLabel ?? t('Keep my changes') }}
        </Button>
      </template>
    </Alert>
    <footer class="flint-actions">
      <Button type="submit" :disabled="!state.canSave" :loading="state.saving">
        {{ saveLabel ?? t('Save') }}
      </Button>
    </footer>
  </form>
</template>
