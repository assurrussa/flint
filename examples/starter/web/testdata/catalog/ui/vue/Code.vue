<script setup lang="ts">
import type { VueFieldProps } from '@assurrussa/flint-vue'

defineProps<VueFieldProps>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
</script>

<template>
  <input type="text" :id="id" data-catalog-code="" :disabled="disabled" autocomplete="off" :spellcheck="false"
         :aria-required="field.required" :aria-invalid="invalid" :aria-describedby="errorId"
         :value="typeof modelValue === 'string' ? modelValue : ''"
         @input="emit('update:modelValue', ($event.target as HTMLInputElement).value.toUpperCase())" />
</template>
