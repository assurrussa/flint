<script setup lang="ts">
import { ref } from 'vue'
import { SelectionForm, type SelectionField } from '@assurrussa/flint-vue/form'

const fields: SelectionField[] = [
  { key: 'title', label: 'Title', kind: 'text' },
  { key: 'services', label: 'Services', kind: 'multiselect', choices: [
    { value: 'delivery', label: 'Delivery' }, { value: 'setup', label: 'Setup' },
  ] },
]
const title = ref('')
const services = ref<string[]>([])
const draft = ref('')
</script>

<template>
  <SelectionForm :fields="fields" :values="{ title, services }"
    @change="(_, value) => title = String(value)"
    @selection="(_, values) => services = values"
    @submit="draft = [title, ...services].join(' · ')">
    <button type="submit">Save draft</button>
    <output>{{ draft }}</output>
  </SelectionForm>
</template>
