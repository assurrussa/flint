<script setup lang="ts">
import { Link } from '@inertiajs/vue3'

defineProps<{
  title: string
  hint?: string
  back?: { url: string; label: string }
}>()
</script>

<template>
  <Link v-if="back?.url" class="flint-link-back" :href="back.url">{{ back.label }}</Link>
  <header class="flint-heading">
    <div class="flint-heading-meta">
      <h1>{{ title }}</h1>
      <p v-if="hint" class="flint-heading-hint">{{ hint }}</p>
    </div>
    <div v-if="$slots.actions || $slots.default" class="flint-heading-actions">
      <slot name="actions" />
      <slot />
    </div>
  </header>
</template>
