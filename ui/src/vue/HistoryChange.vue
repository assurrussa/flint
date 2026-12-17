<script setup lang="ts">
import type { Change } from '../shared/history.ts'
import { display } from '../shared/list.ts'
import { useLocale } from './locale.ts'

const { locale, t } = useLocale()
defineProps<{ change: Change, proposed?: boolean }>()
</script>

<template>
  <span class="flint-history-change">
    <strong>{{ change.label }}</strong>
    <span>{{ t('Before') }} <del>{{ display(change.before, locale.language, change.currency) }}</del> → {{ t(proposed ? 'Proposed value' : 'After') }} <ins>{{ display(change.after, locale.language, change.currency) }}</ins></span>
  </span>
</template>
