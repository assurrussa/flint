<script setup lang="ts">
import type { SettingComponentProps } from '@assurrussa/flint-vue'

defineProps<SettingComponentProps>()
</script>

<template>
  <p data-testid="consumer-appearance">Custom control for {{ setting.title }}</p>
</template>
