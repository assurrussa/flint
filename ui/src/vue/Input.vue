<script setup lang="ts">
const value = defineModel<string | number>()
</script>

<template>
  <input v-model="value" class="flint-input" />
</template>
