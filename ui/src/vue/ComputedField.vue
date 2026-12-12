<script setup lang="ts">
defineProps<{ label: string, id: string, text: string, error?: string }>()
</script>

<template>
  <div class="flint-field flint-computed" :data-field-invalid="error ? '' : undefined">
    <label :for="id">{{ label }}</label>
    <output :id="id" :aria-describedby="error ? id + '-error' : undefined">{{ text }}</output>
    <p v-if="error" :id="id + '-error'" class="flint-field-error">{{ error }}</p>
  </div>
</template>
