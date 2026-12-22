<script setup lang="ts">
import type { FormProps, FormValue } from '../contract.ts'
import SelectionForm from './SelectionForm.vue'

const props = defineProps<FormProps>()
const emit = defineEmits<{ change: [key: string, value: FormValue], submit: [] }>()
</script>

<template>
  <SelectionForm v-bind="props" @change="(key, value) => emit('change', key, value)" @submit="emit('submit')">
    <slot />
  </SelectionForm>
</template>
