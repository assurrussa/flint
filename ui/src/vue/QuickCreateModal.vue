<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, watch } from 'vue'
import type { FieldValue, QuickCreateForm, Values } from '../shared/contracts.ts'
import { notifyServer } from '../shared/feedback.ts'
import { localized, localizedError, localizedTitle } from '../shared/locale.ts'
import { panelRequest } from '../shared/panelRequest.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { focusFirstInvalid } from '../shared/writeState.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{
  form: QuickCreateForm
  trigger?: HTMLElement | null
}>()

const emit = defineEmits<{
  created: [payload: { id: string; label: string }]
  close: []
}>()

const { locale, t } = useLocale()
const dialog = shallowRef<HTMLDialogElement>()
const values = ref<Values>(buildInitial(props.form))
const errors = ref<Record<string, string>>({})
const message = ref('')
const busy = ref(false)

function buildInitial(form: QuickCreateForm): Values {
  const init: Values = { ...(form.initialValues ?? {}) }
  for (const f of form.fields) {
    if (f.kind === 'boolean' && !f.nullable && !Object.hasOwn(init, f.key)) {
      init[f.key] = false
    }
  }
  return init
}

watch(dialog, (element, _, cleanup) => {
  if (element) cleanup(openFormDialog(element, () => { if (!busy.value) emit('close') }, props.trigger ?? undefined))
}, { flush: 'post' })

function setValue(key: string, value: FieldValue) {
  values.value = { ...values.value, [key]: value }
  if (Object.hasOwn(errors.value, key)) {
    const next = { ...errors.value }
    delete next[key]
    errors.value = next
  }
}

async function submit() {
  if (busy.value) return
  busy.value = true
  errors.value = {}
  message.value = ''
  try {
    const { response, data } = await panelRequest<{
      id?: string
      label?: string
      errors?: Record<string, string>
      message?: string
      code?: string
      notification?: unknown
    }>(props.form.submitUrl, { method: 'POST', body: { values: values.value } })
    if (response.ok && data?.id) {
      notifyServer(data.notification)
      emit('created', { id: data.id, label: data.label || data.id })
      return
    }
    if (data?.errors) errors.value = data.errors
    message.value = data?.message || data?.code
      ? localizedError(locale.value.language, data.message ?? '', data.code)
      : t('The operation could not be completed.')
    void nextTick(() => focusFirstInvalid(dialog.value ?? null))
  } catch {
    message.value = t('The operation could not be completed.')
  } finally {
    busy.value = false
  }
}

const title = computed(() => localizedTitle(locale.value.language, props.form))
</script>

<template>
  <Teleport to="body">
    <dialog
      ref="dialog"
      class="flint-editor-dialog"
      data-surface="modal"
      :data-quick-create="form.resource"
      aria-labelledby="flint-quick-create-title"
    >
      <div class="flint-edit">
        <header class="flint-heading">
          <h1 id="flint-quick-create-title">{{ t('Create') }} · {{ title }}</h1>
        </header>
        <form class="flint-panel flint-form" @submit.prevent.stop="submit">
          <p v-if="message" role="alert" tabindex="-1" class="flint-alert">{{ message }}</p>
          <div
            v-for="field in form.fields"
            :key="field.key"
            class="flint-field"
            :data-field-invalid="errors[field.key] ? '' : undefined"
            :data-required="field.required ? '' : undefined"
          >
            <label :for="`flint-qc-${form.resource}-${field.key}`">{{ localized(locale.language, field.label, field.labels) }}</label>
            <select
              v-if="form.choices?.[field.key]"
              :id="`flint-qc-${form.resource}-${field.key}`"
              :value="values[field.key] == null ? '' : String(values[field.key])"
              :disabled="busy"
              :required="field.required"
              :aria-invalid="!!errors[field.key]"
              :aria-describedby="errors[field.key] ? `flint-qc-${form.resource}-${field.key}-error` : undefined"
              @change="setValue(field.key, ($event.currentTarget as HTMLSelectElement).value === '' && field.nullable ? null : ($event.currentTarget as HTMLSelectElement).value)"
            >
              <option value="">{{ t('Choose an option') }}</option>
              <option v-for="c in form.choices[field.key]" :key="c.value" :value="c.value">{{ c.label }}</option>
            </select>
            <input
              v-else-if="field.kind === 'boolean'"
              :id="`flint-qc-${form.resource}-${field.key}`"
              type="checkbox"
              :checked="values[field.key] === true"
              :disabled="busy"
              :aria-invalid="errors[field.key] ? true : undefined"
              :aria-describedby="errors[field.key] ? `flint-qc-${form.resource}-${field.key}-error` : undefined"
              @change="setValue(field.key, ($event.currentTarget as HTMLInputElement).checked)"
            >
            <input
              v-else-if="field.kind === 'date'"
              :id="`flint-qc-${form.resource}-${field.key}`"
              type="date"
              :value="typeof values[field.key] === 'string' ? values[field.key] : ''"
              :disabled="busy"
              :required="field.required"
              :aria-invalid="!!errors[field.key]"
              :aria-describedby="errors[field.key] ? `flint-qc-${form.resource}-${field.key}-error` : undefined"
              @input="setValue(field.key, ($event.currentTarget as HTMLInputElement).value === '' && field.nullable ? null : ($event.currentTarget as HTMLInputElement).value)"
            >
            <textarea
              v-else-if="field.kind === 'textarea'"
              :id="`flint-qc-${form.resource}-${field.key}`"
              :value="values[field.key] == null ? '' : String(values[field.key])"
              :disabled="busy"
              :required="field.required"
              :aria-invalid="!!errors[field.key]"
              :aria-describedby="errors[field.key] ? `flint-qc-${form.resource}-${field.key}-error` : undefined"
              @input="setValue(field.key, ($event.currentTarget as HTMLTextAreaElement).value === '' && field.nullable ? null : ($event.currentTarget as HTMLTextAreaElement).value)"
            />
            <input
              v-else
              :id="`flint-qc-${form.resource}-${field.key}`"
              type="text"
              :inputmode="field.kind === 'integer' ? 'numeric' : field.kind === 'decimal' || field.kind === 'float' ? 'decimal' : undefined"
              :value="values[field.key] == null ? '' : String(values[field.key])"
              :disabled="busy"
              :required="field.required"
              :aria-invalid="!!errors[field.key]"
              :aria-describedby="errors[field.key] ? `flint-qc-${form.resource}-${field.key}-error` : undefined"
              @input="setValue(field.key, ($event.currentTarget as HTMLInputElement).value === '' && field.nullable ? null : ($event.currentTarget as HTMLInputElement).value)"
            >
            <p v-if="errors[field.key]" :id="`flint-qc-${form.resource}-${field.key}-error`" class="flint-field-error">{{ errors[field.key] }}</p>
          </div>
          <footer class="flint-actions flint-editor-actions">
            <button type="button" class="flint-button flint-button-secondary" :disabled="busy" @click="!busy && emit('close')">
              {{ t('Cancel') }}
            </button>
            <button type="submit" class="flint-button" :disabled="busy">
              {{ t('Create') }}
            </button>
          </footer>
        </form>
      </div>
    </dialog>
  </Teleport>
</template>
