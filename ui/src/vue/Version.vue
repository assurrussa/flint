<script setup lang="ts">
import type { SlotProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'

defineProps<SlotProps>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-version">Flint · {{ flintVersion || t('development build') }}</div>
</template>
