<script setup lang="ts">
import { ref } from 'vue'
import { TagsField, type Field } from '@assurrussa/flint-vue'

const field: Field = {
  key: 'tags', label: 'Tags', kind: 'tags',
  read: true, create: true, update: true, nullable: false, required: false, filter: false,
  tags: { suggestions: ['release', 'urgent'] },
}
const tags = ref<string[]>(['release'])
</script>

<template>
  <TagsField id="tags" :field="field" v-model="tags" :disabled="false" />
</template>
