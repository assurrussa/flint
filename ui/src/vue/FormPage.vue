<script setup lang="ts">
import type { FormProps } from '../shared/contracts.ts'
import FormEditor from './FormEditor.vue'

const props = defineProps<FormProps>()
</script>

<template>
  <FormEditor :key="submitUrl ?? JSON.stringify([resource.url, record?.id, mode])" v-bind="props" />
</template>
