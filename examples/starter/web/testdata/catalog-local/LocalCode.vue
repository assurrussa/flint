<script setup lang="ts">
import { useLocale, type VueFieldProps } from '@assurrussa/flint-vue'
import Code from '@example/flint-catalog/vue/Code'

const props = defineProps<VueFieldProps>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()
const { t } = useLocale()
</script>

<template>
  <Code v-bind="props" @update:model-value="emit('update:modelValue', $event)" />
  <small data-catalog-hint="">{{ t('catalog.codeHint') }}</small>
</template>
