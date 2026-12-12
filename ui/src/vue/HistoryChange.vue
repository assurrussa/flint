<script setup lang="ts">
import type { Change } from '../shared/history.ts'
import { display } from '../shared/list.ts'
import { useLocale } from './locale.ts'

const { locale } = useLocale()
defineProps<{ change: Change }>()
</script>

<template>
  <span class="flint-history-change">
    <strong>{{ change.label }}</strong>
    <span><del>{{ display(change.before, locale.language, change.currency) }}</del> → <ins>{{ display(change.after, locale.language, change.currency) }}</ins></span>
  </span>
</template>
