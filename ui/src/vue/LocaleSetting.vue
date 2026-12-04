<script setup lang="ts">
import { useId } from 'vue'

import { currentLocale } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ localeUrl?: string }>()
const { locale, t } = useLocale()
const id = useId()

function change(event: Event) {
  if (props.localeUrl && event.target instanceof HTMLSelectElement) {
    void currentLocale.save(props.localeUrl, event.target.value === 'ru' ? 'ru' : 'en')
  }
}
</script>

<template>
  <div v-if="localeUrl" class="flint-mode">
    <label :for="id">{{ t('Interface language') }}</label>
    <select :id="id" :value="locale.language" :disabled="locale.saving" @change="change">
      <option value="en" lang="en">English</option>
      <option value="ru" lang="ru">Русский</option>
    </select>
    <p v-if="locale.error" class="flint-field-error" role="status">{{ t(locale.error) }}</p>
  </div>
</template>
