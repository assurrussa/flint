<script setup lang="ts">
import { computed, onScopeDispose, shallowRef } from 'vue'

import { currentAppearance, modes, nextMode } from '../shared/appearance.ts'
import type { SlotProps } from '../shared/contracts.ts'
import { modeIcons } from '../shared/icons.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<SlotProps>()
const state = shallowRef(currentAppearance.getState())
onScopeDispose(currentAppearance.subscribe(() => { state.value = currentAppearance.getState() }))
const { t } = useLocale()
const next = computed(() => nextMode(state.value.mode))
const label = computed(() => t('{mode}. Switch to {next} mode', {
  mode: t(modes[state.value.mode]), next: t(modes[next.value]),
}))
</script>

<template>
  <div v-if="themeUrl" class="flint-header-control">
    <button class="flint-icon-button" :title="label" :aria-label="label" :disabled="state.savingMode" type="button"
            @click="currentAppearance.setMode(next, themeUrl)">
      <Icon :name="modeIcons[state.mode]" /><span class="flint-theme-label">{{ t(modes[state.mode]) }}</span>
    </button>
    <span v-if="state.modeError" class="flint-header-error" role="status">{{ t(state.modeError) }}</span>
  </div>
</template>
