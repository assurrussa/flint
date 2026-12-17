<script setup lang="ts">
import { PageHeader, Panel, type PageProps } from '@assurrussa/flint-vue'
import type { Detail } from '../reports'
import '../reports.css'

defineProps<PageProps<Detail>>()
</script>

<template>
  <PageHeader :title="page.title" :back="page.back?.url ? { url: page.back.url, label: 'Back to reviews' } : undefined" />
  <Panel class="review-detail" :title="data.title">
    <p>{{ data.author }} · {{ data.published ? 'Published' : 'Pending' }}</p>
    <blockquote>{{ data.body }}</blockquote>
  </Panel>
</template>
