<script setup lang="ts">
import { onScopeDispose, shallowRef, useId } from 'vue'

import { currentAppearance, modes, type Mode } from '../shared/appearance.ts'

import { useLocale } from './locale.ts'

const props = defineProps<{ label: string, url: string }>()
const { t } = useLocale()

const id = useId()
const state = shallowRef(currentAppearance.getState())
onScopeDispose(currentAppearance.subscribe(() => { state.value = currentAppearance.getState() }))

function change(event: Event) {
  void currentAppearance.setMode((event.target as HTMLSelectElement).value as Mode, props.url)
}
</script>

<template>
  <div class="flint-mode">
    <label :for="id">{{ t(label) }}</label>
    <select :id="id" :value="state.mode" :disabled="state.savingMode" @change="change">
      <option v-for="(name, value) in modes" :key="value" :value="value">{{ t(name) }}</option>
    </select>
    <p v-if="state.modeError" class="flint-field-error" role="status">{{ t(state.modeError) }}</p>
  </div>
</template>
