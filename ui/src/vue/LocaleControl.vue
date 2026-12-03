<script setup lang="ts">
import { useTemplateRef, watch } from 'vue'

import type { SlotProps } from '../shared/contracts.ts'
import { currentLocale, type Language } from '../shared/locale.ts'
import { closeDisclosure, handleDisclosure } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<SlotProps>()
const { locale, t } = useLocale()
const details = useTemplateRef<HTMLDetailsElement>('details')
const languageOptions = { en: 'English', ru: 'Русский' } as const
watch(details, (element, _, cleanup) => {
  if (element) cleanup(handleDisclosure(element))
})

function change(language: Language) {
  closeDisclosure(details.value)
  if (props.localeUrl) void currentLocale.save(props.localeUrl, language)
}
</script>

<template>
  <div v-if="localeUrl" class="flint-header-control">
    <details ref="details" class="flint-locale" :aria-busy="locale.saving">
      <summary :title="t('Language')">
        <Icon name="language" /><span class="flint-sr-only">{{ t('Language') }} </span><span>{{ locale.language.toUpperCase() }}</span>
      </summary>
      <div class="flint-header-menu flint-locale-menu">
        <button v-for="(name, option) in languageOptions" :key="option" type="button" :lang="option"
                :disabled="locale.saving" :aria-pressed="locale.language === option" @click="change(option)">
          {{ name }}<Icon v-if="locale.language === option" name="check" />
        </button>
      </div>
    </details>
    <span v-if="locale.error" class="flint-header-error" role="status">{{ t(locale.error) }}</span>
  </div>
</template>
