<script setup lang="ts">
import { computed, ref } from 'vue'
import { Wizard, type WizardAction } from '@assurrussa/flint-vue-components/form'

const step = ref('details')
const contact = ref(true)
const venue = ref('')
const phone = ref('')
const saved = ref(0)
const steps = computed(() => [
  { key: 'details', title: 'Venue' },
  { key: 'phone', title: 'Phone', optional: true, hidden: !contact.value },
  { key: 'check', title: 'Review' },
])
async function move(action: WizardAction) {
  if (action === 'finish') {
    await new Promise(resolve => setTimeout(resolve, 150))
    saved.value++
    return
  }
  if (action === 'skip') phone.value = ''
  if (action === 'back') step.value = step.value === 'check' && contact.value ? 'phone' : 'details'
  else step.value = step.value === 'details' && contact.value ? 'phone' : 'check'
}
</script>
<template>
  <Wizard :steps="steps" :step="step" :busy="saved !== 0" :on-action="move">
    <template v-if="step === 'details'">
      <label>Venue name <input v-model="venue" /></label>
      <label><input type="checkbox" v-model="contact" /> Add phone</label>
    </template>
    <label v-else-if="step === 'phone'">Phone number <input v-model="phone" /></label>
    <p v-else>{{ venue }} {{ contact ? phone : '' }}</p>
    <output>Saved {{ saved }}</output>
  </Wizard>
</template>
