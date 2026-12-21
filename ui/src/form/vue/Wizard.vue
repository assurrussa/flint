<script setup lang="ts">
import type { WizardProps } from '../wizard.ts'
import WizardActions from './WizardActions.vue'
import WizardProgress from './WizardProgress.vue'
const props = defineProps<WizardProps>()
</script>
<template>
  <div class="flint-wizard" :aria-busy="busy">
    <WizardProgress v-bind="props" />
    <slot />
    <WizardActions v-bind="props" />
  </div>
</template>
