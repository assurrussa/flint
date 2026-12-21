<script setup lang="ts">
import { ref } from 'vue'
import { Wizard, type WizardAction } from '@assurrussa/flint-vue/form'

const steps = [{ key: 'venue', title: 'Venue' }, { key: 'review', title: 'Review' }]
const step = ref('venue')
const name = ref('Harbour Hall')
const confirmed = ref('')

function move(action: WizardAction) {
  if (action === 'finish') confirmed.value = name.value
  step.value = action === 'next' ? 'review' : 'venue'
}
</script>

<template>
  <Wizard :steps="steps" :step="step" :on-action="move">
    <label v-if="step === 'venue'">Venue name <input v-model="name" /></label>
    <p v-else>{{ name }}</p>
    <output v-if="confirmed">Confirmed {{ confirmed }}</output>
  </Wizard>
</template>
