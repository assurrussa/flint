<script setup lang="ts">
import { ref } from 'vue'
import { IconButton } from '@assurrussa/flint-vue'

const saved = ref(false)
</script>

<template>
  <IconButton :icon="saved ? 'check' : 'star'" :label="saved ? 'Saved' : 'Save for later'"
    :aria-pressed="saved" @click="saved = !saved" />
</template>
