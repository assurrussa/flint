<script setup lang="ts">
import { ref } from 'vue'
import { FormField, RichTextEditor } from '@assurrussa/flint-vue'

const body = ref('')
</script>

<template>
  <FormField id="sample-body" label="Article">
    <RichTextEditor id="sample-body" v-model="body" />
  </FormField>
</template>
