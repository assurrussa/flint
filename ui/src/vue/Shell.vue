<script setup lang="ts">
import { Head, Link } from '@inertiajs/vue3'

import type { ShellProps } from '../shared/contracts.ts'

defineProps<ShellProps & { title: string, active?: string }>()
</script>

<template>
  <div class="flint-layout">
    <Head :title="title" />
    <aside class="flint-sidebar">
      <div class="flint-brand">Flint</div>
      <nav class="flint-nav" aria-label="Administration">
        <Link v-for="link in navigation ?? []" :key="link.url" :href="link.url"
              :aria-current="link.url === active ? 'page' : undefined">
          {{ link.title }}
        </Link>
      </nav>
      <a class="flint-home" :href="homeUrl ?? '/'">Back to application</a>
    </aside>
    <main class="flint-main"><slot /></main>
  </div>
</template>
