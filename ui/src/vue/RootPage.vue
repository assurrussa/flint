<script setup lang="ts">
import { panelURL } from '../shared/panelPath.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
const { t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t('Dashboard')" :active="panelURL()">
    <header class="flint-heading"><h1>{{ t('Dashboard') }}</h1></header>
  </Shell>
</template>
