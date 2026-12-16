<script setup lang="ts">
import { computed, useTemplateRef, watch } from 'vue'

import type { SlotProps } from '../shared/contracts.ts'
import { currentLocale, type Language } from '../shared/locale.ts'
import { closeDisclosure, handleDisclosure } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<SlotProps>()
const { locale, t } = useLocale()
const details = useTemplateRef<HTMLDetailsElement>('details')
const options = computed(() => props.locales?.length ? props.locales : locale.value.locales)
const shortLabel = computed(() =>
  options.value.find(option => option.code === locale.value.language)?.shortLabel ?? locale.value.language.toUpperCase())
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
        <Icon name="language" /><span class="flint-sr-only">{{ t('Language') }} </span><span>{{ shortLabel }}</span>
      </summary>
      <div class="flint-header-menu flint-locale-menu">
        <button v-for="option in options" :key="option.code" type="button" :lang="option.code"
                :disabled="locale.saving" :aria-pressed="locale.language === option.code" @click="change(option.code)">
          {{ option.label }}<Icon v-if="locale.language === option.code" name="check" />
        </button>
      </div>
    </details>
    <span v-if="locale.error" class="flint-header-error" role="status">{{ t(locale.error) }}</span>
  </div>
</template>
