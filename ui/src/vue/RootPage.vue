<script setup lang="ts">
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
const { t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t('Dashboard')" active="/admin">
    <header class="flint-heading"><h1>{{ t('Dashboard') }}</h1></header>
  </Shell>
</template>
