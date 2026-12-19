<script setup lang="ts">
import { computed, ref } from 'vue'
import { DataGrid } from '@assurrussa/flint-vue-components/datagrid'
import { Form, type FormField } from '@assurrussa/flint-vue-components/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const columns = [{ key: 'title', label: 'Drafts' }]
const titles = ref(['A weekend by the coast'])
const title = ref('')
const error = ref('')
const rows = computed(() => titles.value.map((title, id) => ({
  id: String(id), values: { title },
})))

function add() {
  if (!title.value.trim()) {
    error.value = 'Enter a title.'
    return
  }
  titles.value.push(title.value.trim())
  title.value = ''
  error.value = ''
}
</script>

<template>
  <Form :fields="fields" :values="{ title }" :errors="{ title: error }"
    @change="(_, value) => title = String(value)" @submit="add">
    <button type="submit">Add draft</button>
  </Form>
  <DataGrid :columns="columns" :rows="rows" empty-label="No drafts" />
</template>
