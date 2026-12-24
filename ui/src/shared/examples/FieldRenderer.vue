<script setup lang="ts">
import { shallowRef } from 'vue'
import { FieldRenderer, type EditorValue, type Field } from '@assurrussa/flint-vue'

const field: Field = {
  key: 'title', label: 'Title', kind: 'text',
  read: true, create: true, update: true, nullable: false, required: true, filter: false,
}
const value = shallowRef<EditorValue>('Launch checklist')
</script>

<template>
  <FieldRenderer :field="field" v-model="value" />
</template>
