<script setup lang="ts">
withDefaults(defineProps<{
  tone?: 'neutral' | 'info' | 'warning' | 'success' | 'danger'
}>(), {
  tone: 'neutral',
})
</script>

<template>
  <span class="flint-record-badge" :data-tone="tone !== 'neutral' ? tone : undefined">
    <slot />
  </span>
</template>
