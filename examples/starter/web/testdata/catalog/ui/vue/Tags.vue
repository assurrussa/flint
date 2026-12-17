<script setup lang="ts">
import { computed } from 'vue'
import type { VueFieldProps } from '@assurrussa/flint-vue'

const props = defineProps<VueFieldProps>()
const emit = defineEmits<{ 'update:modelValue': [value: string[]] }>()
const selected = computed({
  get: () => Array.isArray(props.modelValue) ? props.modelValue : [],
  set: (values: string[]) => emit('update:modelValue', values),
})
</script>

<template>
  <select multiple :id="id" :data-catalog-tags="Array.isArray(modelValue) ? 'list' : 'none'" :disabled="disabled" v-model="selected"
          :aria-required="field.required" :aria-invalid="invalid" :aria-describedby="errorId">
    <option v-for="choice in choices" :key="choice.value" :value="choice.value" :disabled="choice.disabled">
      {{ choice.label }}
    </option>
  </select>
</template>
