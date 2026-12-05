<script setup lang="ts">
import type { SlotProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'

defineProps<SlotProps>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-version">
    <span>Flint · {{ flintVersion || t('development build') }}</span>
    <div v-if="!flintVersion && flintDevelopment?.revision" class="flint-version-source">
      <bdi v-if="flintDevelopment.branch">{{ flintDevelopment.branch }}</bdi>
      <code>{{ flintDevelopment.revision }}</code>
      <span v-if="flintDevelopment.modified">{{ t('uncommitted changes') }}</span>
    </div>
  </div>
</template>
