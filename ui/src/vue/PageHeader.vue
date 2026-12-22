<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import Icon from './Icon.vue'

defineProps<{
  title: string
  tooltip?: string
  hint?: string
  back?: { url: string; label: string }
}>()
</script>

<template>
  <header class="flint-heading">
    <Link v-if="back?.url" class="flint-button flint-button-secondary flint-editor-back" :href="back.url"
          :title="back.label" :aria-label="back.label"><Icon name="back" /></Link>
    <div class="flint-heading-meta">
      <h1 :tabindex="tooltip ? 0 : undefined" :data-flint-tooltip="tooltip">{{ title }}</h1>
      <p v-if="hint" class="flint-heading-hint">{{ hint }}</p>
    </div>
    <div v-if="$slots.actions || $slots.default" class="flint-heading-actions">
      <slot name="actions" />
      <slot />
    </div>
  </header>
</template>
