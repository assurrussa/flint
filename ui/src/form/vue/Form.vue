<script setup lang="ts">
import { computed, useId } from 'vue'

import { formControls, type FormProps, type FormValue } from '../contract.ts'
import '../form.css'

const props = defineProps<FormProps>()
const emit = defineEmits<{ change: [key: string, value: FormValue], submit: [] }>()
const prefix = useId()
const controls = computed(() => formControls(props, prefix))
</script>

<template>
  <form class="flint-standalone-form" novalidate @submit.prevent="!disabled && emit('submit')">
    <div v-for="field in controls" :key="field.key" class="flint-field" :data-field-invalid="field.error ? '' : undefined">
      <label v-if="field.kind === 'checkbox'" class="flint-checkbox">
        <input v-bind="field.attrs" type="checkbox" :checked="field.checked"
          @change="emit('change', field.key, ($event.target as HTMLInputElement).checked)">
        {{ field.label }}
      </label>
      <template v-else>
        <label :for="field.id">{{ field.label }}</label>
        <textarea v-if="field.kind === 'textarea'" v-bind="field.attrs" rows="7" :value="field.value" :readonly="field.readOnly"
          @input="emit('change', field.key, ($event.target as HTMLTextAreaElement).value)" />
        <select v-else-if="field.kind === 'select'" v-bind="field.attrs" :value="field.value"
          @change="emit('change', field.key, ($event.target as HTMLSelectElement).value)">
          <option v-if="field.blank" value="">—</option>
          <option v-if="field.unavailable" :value="field.value" disabled>{{ field.value }}</option>
          <option v-for="choice in field.options" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
        </select>
        <input v-else v-bind="field.attrs" :type="field.inputType" :step="field.step" :readonly="field.readOnly" :value="field.value"
          @input="emit('change', field.key, ($event.target as HTMLInputElement).value)">
      </template>
      <p v-if="field.hint" class="flint-field-hint" :id="field.id + '-hint'">{{ field.hint }}</p>
      <p v-if="field.error" class="flint-field-error" :id="field.id + '-error'">{{ field.error }}</p>
    </div>
    <slot />
  </form>
</template>
