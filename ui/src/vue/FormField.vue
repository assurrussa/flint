<script setup lang="ts">
import { computed, useId } from 'vue'

const props = defineProps<{
  id?: string
  label: string
  hint?: string
  error?: string
  required?: boolean
}>()

const generatedId = useId()
const fieldId = computed(() => props.id ?? generatedId)
const hintId = computed(() => props.hint ? `${fieldId.value}-hint` : undefined)
const errorId = computed(() => props.error ? `${fieldId.value}-error` : undefined)
</script>

<template>
  <div class="flint-field" :data-field-invalid="error ? '' : undefined" :data-required="required ? '' : undefined">
    <label :id="fieldId + '-label'" :for="fieldId">{{ label }}</label>
    <slot :field-id="fieldId" :hint-id="hintId" :error-id="errorId" />
    <p v-if="hint" :id="hintId" class="flint-field-hint">{{ hint }}</p>
    <p v-if="error" :id="errorId" role="alert" class="flint-field-error">{{ error }}</p>
  </div>
</template>
