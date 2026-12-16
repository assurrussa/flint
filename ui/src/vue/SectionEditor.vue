<script setup lang="ts">
import { computed, toRef, useId } from 'vue'

import type { Localized, SectionDescriptor, SectionResult } from '../shared/contracts.ts'
import { notify } from '../shared/feedback.ts'
import { localized } from '../shared/locale.ts'
import Alert from './Alert.vue'
import Button from './Button.vue'
import FormField from './FormField.vue'
import { useDraftGuard, useSectionEditor } from './composables.ts'
import { useLocale } from './locale.ts'

export interface SectionFieldSpec {
  key: string
  label: string
  labels?: Localized
  type?: string
  required?: boolean
  placeholder?: string
}

const props = withDefaults(defineProps<{
  section: SectionDescriptor
  fields: readonly SectionFieldSpec[]
  saveLabel?: string
  savedMessage?: string
  useCurrentLabel?: string
  keepDraftLabel?: string
  stoppedMessage?: string
}>(), {
  savedMessage: 'Section saved.',
})

const emit = defineEmits<{ saved: [section: SectionDescriptor, result: SectionResult] }>()
const { locale, t } = useLocale()
const baseId = useId()

const { state, setValue, save, resolveConflict } = useSectionEditor(toRef(props, 'section'), {
  stoppedMessage: props.stoppedMessage,
  onSaved: (latest, result) => {
    if (props.savedMessage) notify({ type: 'success', message: t(props.savedMessage) })
    emit('saved', latest, result)
  },
})

useDraftGuard(() => state.value.dirty || state.value.saving)
const generalError = computed(() =>
  state.value.stopped || (!Object.keys(state.value.errors).length && state.value.phase === 'error') ? state.value.message : '',
)
</script>

<template>
  <form class="flint-panel flint-form" @submit.prevent="save">
    <FormField
      v-for="field in fields"
      :key="field.key"
      :id="`${baseId}-${field.key}`"
      :label="localized(locale.language, field.label, field.labels)"
      :error="state.errors[field.key]"
      :required="field.required"
    >
      <input
        :id="`${baseId}-${field.key}`"
        :type="field.type ?? 'text'"
        :value="String(state.values[field.key] ?? '')"
        :placeholder="field.placeholder"
        :readonly="state.stopped"
        :aria-invalid="!!state.errors[field.key] || undefined"
        @input="setValue(field.key, ($event.target as HTMLInputElement).value)"
      >
    </FormField>
    <Alert v-if="generalError" tone="error">{{ t(generalError) }}</Alert>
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
