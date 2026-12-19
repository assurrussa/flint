<script setup lang="ts">
import { ref } from 'vue'
import { Alert, Button } from '@assurrussa/flint-vue'

const ready = ref(false)
</script>

<template>
  <Alert :tone="ready ? 'success' : 'info'" role="status">
    {{ ready ? 'Your draft is ready.' : 'Waiting for review.' }}
    <template #actions>
      <Button variant="secondary" @click="ready = !ready">
        {{ ready ? 'Reset' : 'Mark as ready' }}
      </Button>
    </template>
  </Alert>
</template>
