<script setup lang="ts">
const value = defineModel<string | number | string[]>()
</script>

<template>
  <select v-model="value" class="flint-select"><slot /></select>
</template>
