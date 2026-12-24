<script setup lang="ts">
import { ref } from 'vue'
import { CodeEditor } from '@assurrussa/flint-vue'

const snippet = ref('{"mode": "strict"}')
</script>

<template>
  <CodeEditor id="config" language="json" v-model="snippet" :disabled="false" />
</template>
