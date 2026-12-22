<script setup lang="ts">
import { ref } from 'vue'
import { Rating } from '@assurrussa/flint-vue'

const value = ref('3')
</script>

<template>
  <Rating label="Quality" :value="value" confirm @change="value = $event" />
</template>
