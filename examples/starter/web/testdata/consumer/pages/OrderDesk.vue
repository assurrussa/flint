<script setup lang="ts">
import type { ActionDescriptor, PageProps } from '@assurrussa/flint-vue'
import ActionDesk from '../ActionDesk.vue'
import type { DeskData } from './actionDesk'

defineProps<PageProps<DeskData<ActionDescriptor>>>()
</script>

<template>
  <ActionDesk :title="page.title" :locale="locale" :data="data" :tickets="false" />
</template>
