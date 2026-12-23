<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, useId } from 'vue'

import { formControls, type SelectionFormProps, type FormValue } from '../contract.ts'
import { acceptText } from '../length.ts'
import { formTooltips } from '../tooltips.ts'
import '../form.css'

const props = defineProps<SelectionFormProps>()
const form = ref<HTMLFormElement>()
let release: (() => void) | undefined
onMounted(() => { if (form.value) release = formTooltips(form.value) })
onUnmounted(() => release?.())
const emit = defineEmits<{ change: [key: string, value: FormValue], selection: [key: string, values: string[]], keyvalue: [key: string, value: Record<string, string>], submit: [] }>()
const prefix = useId()
const rejected = ref<string>()
const drafts = ref<Record<string, string>>({})
const controls = computed(() => formControls(props, prefix, rejected.value))
function edit(field: ReturnType<typeof formControls>[number], event: Event) {
  const input = event.target as HTMLInputElement | HTMLTextAreaElement
  const accepted = acceptText(field, field.value, input)
  rejected.value = accepted ? undefined : field.key
  if (accepted) emit('change', field.key, input.value)
}
function editTags(key: string, event: Event) {
  const raw = (event.target as HTMLInputElement).value
  drafts.value = { ...drafts.value, [key]: raw }
  emit('selection', key, raw.split(',').map(item => item.trim()).filter(Boolean))
}
function editKeyValue(key: string, event: Event) {
  const raw = (event.target as HTMLTextAreaElement).value
  drafts.value = { ...drafts.value, [key]: raw }
  const next: Record<string, string> = Object.create(null) as Record<string, string>
  for (const line of raw.split('\n')) {
    const sep = line.indexOf('=')
    if (sep <= 0) continue
    const k = line.slice(0, sep).trim()
    if (!k) continue
    Object.defineProperty(next, k, { value: line.slice(sep + 1).trim(), enumerable: true, configurable: true, writable: true })
  }
  emit('keyvalue', key, next)
}
function clearDraft(key: string) {
  if (!Object.hasOwn(drafts.value, key)) return
  const next = { ...drafts.value }
  delete next[key]
  drafts.value = next
}
</script>

<template>
  <form ref="form" class="flint-standalone-form" novalidate @submit.prevent="!disabled && !controls.some(f => !f.readOnly && f.limit?.over) && emit('submit')">
    <div v-for="field in controls" :key="field.key" class="flint-field" :data-field-invalid="field.error ? '' : undefined">
      <label v-if="field.kind === 'checkbox'" class="flint-checkbox">
        <input v-bind="field.attrs" type="checkbox" :checked="field.checked"
          @change="emit('change', field.key, ($event.target as HTMLInputElement).checked)">
        {{ field.label }}
      </label>
      <template v-else>
        <label :for="field.id">{{ field.label }}</label>
        <textarea v-if="field.kind === 'textarea'" v-bind="field.attrs" rows="7" :value="field.value" :readonly="field.readOnly"
          @input="edit(field, $event)" />
        <slot v-else-if="field.kind === 'multiselect'" name="selection" :field="field">
          <select v-bind="field.attrs" multiple
            @change="emit('selection', field.key, Array.from(($event.target as HTMLSelectElement).selectedOptions, option => option.value))">
            <option v-for="choice in field.options" :key="choice.value" :value="choice.value" :selected="field.selected.includes(choice.value)">{{ choice.label }}</option>
          </select>
        </slot>
        <input v-else-if="field.kind === 'tags'" v-bind="field.attrs" type="text" :readonly="field.readOnly"
               :value="Object.hasOwn(drafts, field.key) ? drafts[field.key] : field.selected.join(', ')"
               @input="editTags(field.key, $event)" @blur="clearDraft(field.key)">
        <textarea v-else-if="field.kind === 'keyvalue'" v-bind="field.attrs" rows="4" :readonly="field.readOnly"
                  :value="Object.hasOwn(drafts, field.key) ? drafts[field.key] : field.entries.map(item => `${item.key}=${item.value}`).join('\n')"
                  @input="editKeyValue(field.key, $event)" @blur="clearDraft(field.key)" />
        <select v-else-if="field.kind === 'select'" v-bind="field.attrs" :value="field.value"
          @change="emit('change', field.key, ($event.target as HTMLSelectElement).value)">
          <option v-if="field.blank" value="">{{ field.placeholder || '—' }}</option>
          <option v-if="field.unavailable" :value="field.value" disabled>{{ field.value }}</option>
          <option v-for="choice in field.options" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
        </select>
        <input v-else v-bind="field.attrs" :type="field.inputType" :step="field.step" :readonly="field.readOnly" :value="field.value"
          @input="edit(field, $event)">
      </template>
      <small v-if="field.limit?.visible" class="flint-length" :id="field.id + '-limit'" :data-over="field.limit.over || rejected === field.key || undefined" aria-live="polite">{{ field.limit.label }}</small>
      <span v-if="field.tooltip" role="tooltip" hidden :id="field.id + '-tip'">{{ field.tooltip }}</span>
      <p v-if="field.hint" class="flint-field-hint" :id="field.id + '-hint'">{{ field.hint }}</p>
      <p v-if="field.error" class="flint-field-error" :id="field.id + '-error'">{{ field.error }}</p>
    </div>
    <slot />
  </form>
</template>
