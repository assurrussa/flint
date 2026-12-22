<script setup lang="ts">
import { useLocale } from './locale.ts'

defineProps<{ locales: string[], disabled?: boolean }>()
const selected = defineModel<string>()
const { t } = useLocale()
</script>

<template>
  <label v-if="locales.length > 1" class="flint-record-language">{{ t('Record language') }}
    <select v-model="selected" class="flint-select" :disabled="disabled">
      <option v-for="code in locales" :key="code" :value="code">{{ code.toUpperCase() }}</option>
    </select>
  </label>
</template>
