<script setup lang="ts">
import { useLocale, type SlotProps } from '@assurrussa/flint-vue'

defineProps<SlotProps<{ label: string }>>()
const { t } = useLocale()
</script>

<template>
  <small>{{ data?.label ?? t('catalog.codeHint') }}</small>
</template>
