<script setup lang="ts">
import type { IconName } from '../shared/icons.ts'
import Icon from './Icon.vue'

withDefaults(defineProps<{
  variant?: 'primary' | 'secondary' | 'danger'
  icon?: IconName
  loading?: boolean
  disabled?: boolean
  type?: 'button' | 'submit' | 'reset'
}>(), {
  variant: 'primary',
  loading: false,
  disabled: false,
  type: 'button',
})
</script>

<template>
  <button
    :type="type"
    class="flint-button"
    :class="{
      'flint-button-secondary': variant === 'secondary',
      'flint-button-danger': variant === 'danger',
    }"
    :disabled="disabled || loading"
    :aria-busy="loading || undefined"
  >
    <Icon v-if="icon" :name="icon" />
    <slot />
  </button>
</template>
