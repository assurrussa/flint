<script setup lang="ts">
import { ref } from 'vue'
import { Button } from '@assurrussa/flint-vue'
import { Form, type FormField } from '@assurrussa/flint-vue/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const title = ref('')
const draft = ref('')
</script>

<template>
  <Form :fields="fields" :values="{ title }" @change="(_, value) => title = String(value)"
    @submit="draft = title.trim()">
    <Button type="submit">Save draft</Button>
    <output>{{ draft }}</output>
  </Form>
</template>
