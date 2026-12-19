<script setup lang="ts">
import { ref } from 'vue'
import { Checkbox } from '@assurrussa/flint-vue'

const subscribed = ref(true)
</script>

<template>
  <Checkbox v-model="subscribed">Email me weekly</Checkbox>
</template>
