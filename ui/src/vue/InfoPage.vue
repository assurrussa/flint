<script setup lang="ts">
import type { InfoProps } from '../shared/contracts.ts'
import { pageBack, pageShell } from '../shared/page.ts'
import { useLocale } from './locale.ts'
import PageHeader from './PageHeader.vue'
import Panel from './Panel.vue'
import Shell from './Shell.vue'

const props = defineProps<InfoProps>()
const { locale } = useLocale()
</script>

<template>
  <Shell v-bind="pageShell(props)" :title="info.title">
    <PageHeader :title="info.title" :back="pageBack(props, info.back, locale.language)" />
    <Panel><p>{{ info.body }}</p></Panel>
  </Shell>
</template>
