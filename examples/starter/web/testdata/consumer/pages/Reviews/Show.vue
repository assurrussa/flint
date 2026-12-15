<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import type { PageProps } from '@assurrussa/flint-vue'
import type { Detail } from '../reports'
import '../reports.css'

defineProps<PageProps<Detail>>()
</script>

<template>
  <Link v-if="page.back?.url" class="flint-link-back" :href="page.back.url">Back to reviews</Link>
  <header class="flint-heading"><h1>{{ page.title }}</h1></header>
  <article class="flint-panel flint-section review-detail">
    <h2>{{ data.title }}</h2>
    <p>{{ data.author }} · {{ data.published ? 'Published' : 'Pending' }}</p>
    <blockquote>{{ data.body }}</blockquote>
  </article>
</template>
