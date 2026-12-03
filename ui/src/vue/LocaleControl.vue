<script setup lang="ts">
import type { SlotProps } from '../shared/contracts.ts'
import { currentLocale } from '../shared/locale.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<SlotProps>()
const { locale, t } = useLocale()

function change(event: Event) {
  if (props.localeUrl && event.target instanceof HTMLSelectElement) {
    void currentLocale.save(props.localeUrl, event.target.value === 'ru' ? 'ru' : 'en')
  }
}
</script>

<template>
  <div v-if="localeUrl" class="flint-header-control">
    <label class="flint-locale">
      <Icon name="language" />
      <select :aria-label="t('Language')" :value="locale.language" :disabled="locale.saving" @change="change">
        <option value="en" lang="en">EN</option><option value="ru" lang="ru">RU</option>
      </select>
    </label>
    <span v-if="locale.error" class="flint-header-error" role="status">{{ t(locale.error) }}</span>
  </div>
</template>
