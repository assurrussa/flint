<script setup lang="ts">
import { Link } from '@inertiajs/vue3'

import type { NavigationLink } from '../shared/contracts.ts'

defineProps<{ active?: string, navigation: NavigationLink[], homeUrl: string }>()
defineEmits<{ select: [event: MouseEvent] }>()
</script>

<template>
  <nav class="flint-nav" aria-label="Administration">
    <Link v-for="link in navigation" :key="link.url" :href="link.url"
          :aria-current="link.url === active ? 'page' : undefined" @click="$emit('select', $event)">
      {{ link.title }}
    </Link>
    <a class="flint-home" :href="homeUrl">Back to application</a>
  </nav>
</template>
