<script setup lang="ts">
import '../shared/chart.css'

withDefaults(defineProps<{
  title?: string
  description?: string
  padding?: 'default' | 'compact' | 'none'
}>(), {
  padding: 'default',
})
</script>

<template>
  <section class="flint-card" :data-padding="padding === 'default' ? undefined : padding">
    <header v-if="title || description || $slots.actions" class="flint-card-header">
      <div>
        <h3 v-if="title" class="flint-card-title">{{ title }}</h3>
        <p v-if="description" class="flint-card-description">{{ description }}</p>
      </div>
      <div v-if="$slots.actions" class="flint-card-actions"><slot name="actions" /></div>
    </header>
    <div><slot /></div>
    <footer v-if="$slots.footer" class="flint-card-footer"><slot name="footer" /></footer>
  </section>
</template>
