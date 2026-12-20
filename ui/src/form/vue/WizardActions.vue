<script setup lang="ts">
import { computed, shallowRef } from 'vue'
import { wizardControls, type WizardAction, type WizardProps } from '../wizard.ts'

const props = defineProps<WizardProps>()
const view = computed(() => wizardControls(props))
const pending = shallowRef(false)
async function dispatch(action: WizardAction, count: number) {
  if (props.busy || pending.value || count > 1) return
  pending.value = true
  try {
    await props.onAction(action)
  } finally {
    pending.value = false
  }
}
</script>
<template>
  <div class="flint-wizard-actions">
    <button v-for="button in view.buttons" :key="button.key" type="button" :data-action="button.key" class="flint-button"
            :class="{ 'flint-button-secondary': !button.primary }" :disabled="pending || busy"
            @click="dispatch(button.key, $event.detail)">{{ button.title }}</button>
  </div>
</template>
