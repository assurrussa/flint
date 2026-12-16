<script setup lang="ts">
withDefaults(defineProps<{
  title?: string
  padded?: boolean
}>(), {
  padded: true,
})
</script>

<template>
  <section class="flint-panel" :class="{ 'flint-section': padded }">
    <h2 v-if="title">{{ title }}</h2>
    <slot />
  </section>
</template>
