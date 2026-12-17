<script setup lang="ts">
import { Input, type VueFieldProps } from '@assurrussa/flint-vue'

defineProps<VueFieldProps>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
</script>

<template>
  <Input type="text" :id="id" data-catalog-code="" :disabled="disabled" autocomplete="off" :spellcheck="false"
         :aria-required="field.required" :aria-invalid="invalid" :aria-describedby="errorId"
         :model-value="typeof modelValue === 'string' ? modelValue : ''"
         @update:model-value="emit('update:modelValue', String($event ?? '').toUpperCase())" />
</template>
