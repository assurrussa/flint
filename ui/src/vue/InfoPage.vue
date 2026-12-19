<script setup lang="ts">
import { computed } from 'vue'

import type { InfoProps } from '../shared/contracts.ts'
import { localizedTitle } from '../shared/locale.ts'
import { pageBack, pageShell } from '../shared/page.ts'
import { useLocale } from './locale.ts'
import PageHeader from './PageHeader.vue'
import Panel from './Panel.vue'
import Shell from './Shell.vue'

const props = defineProps<InfoProps>()
const { locale } = useLocale()
const title = computed(() => localizedTitle(locale.value.language, props.info))
</script>

<template>
  <Shell v-bind="pageShell(props)" :title="title">
    <PageHeader :title="title" :back="pageBack(props, info.back, locale.language)" />
    <Panel><p>{{ info.body }}</p></Panel>
  </Shell>
</template>
