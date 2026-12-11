<script setup lang="ts">
import { Link } from '@inertiajs/vue3'

import type { InfoProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<InfoProps>()
const { locale } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="info.title">
    <Link v-if="info.back?.url" :href="info.back.url" class="flint-link-back">{{ localized(locale.language, info.back.title, info.back.titles) }}</Link>
    <header class="flint-heading"><h1>{{ info.title }}</h1></header>
    <section class="flint-panel flint-section"><p>{{ info.body }}</p></section>
  </Shell>
</template>
