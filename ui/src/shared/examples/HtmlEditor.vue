<script setup lang="ts">
import { ref } from 'vue'
import { HtmlEditor } from '@assurrussa/flint-vue'

const source = ref('<p>Night train</p>')
</script>

<template>
  <HtmlEditor id="sample-html" label="Introduction" :value="source" @change="source = $event" />
</template>
