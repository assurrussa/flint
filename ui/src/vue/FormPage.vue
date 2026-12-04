<script setup lang="ts">
import type { FormProps } from '../shared/contracts.ts'
import FormEditor from './FormEditor.vue'

const props = defineProps<FormProps>()
</script>

<template>
  <FormEditor :key="submitUrl" v-bind="props" />
</template>
