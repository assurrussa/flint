<script setup lang="ts">
import { ref } from 'vue'
import { MarkdownEditor } from '@assurrussa/flint-vue'

const notes = ref('# Release notes\n\n- Added summaries')
</script>

<template>
  <MarkdownEditor id="notes" v-model="notes" :disabled="false" />
</template>
