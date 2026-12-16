<script setup lang="ts">
import { computed, useId } from 'vue'

import { currentLocale, type LocaleSpec } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

defineOptions({ inheritAttrs: false })
const props = defineProps<{ localeUrl?: string, locales?: LocaleSpec[] }>()
const { locale, t } = useLocale()
const id = useId()
const options = computed(() => props.locales?.length ? props.locales : locale.value.locales)

function change(event: Event) {
  if (props.localeUrl && event.target instanceof HTMLSelectElement) {
    void currentLocale.save(props.localeUrl, event.target.value)
  }
}
</script>

<template>
  <div v-if="localeUrl" class="flint-mode">
    <label :for="id">{{ t('Interface language') }}</label>
    <select :id="id" :value="locale.language" :disabled="locale.saving" @change="change">
      <option v-for="option in options" :key="option.code" :value="option.code" :lang="option.code">{{ option.label }}</option>
    </select>
    <p v-if="locale.error" class="flint-field-error" role="status">{{ t(locale.error) }}</p>
  </div>
</template>
