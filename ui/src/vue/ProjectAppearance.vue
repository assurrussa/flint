<script setup lang="ts">
import { onScopeDispose, shallowRef } from 'vue'

import {
  createProjectEditor, describeProject, fills, palettes, selectFill, type Fill, type Mode, type Palette, type ProjectAppearance,
} from '../shared/appearance.ts'
import { localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import AppearancePreview from './AppearancePreview.vue'

const { t, locale } = useLocale()
const props = defineProps<{ initial: ProjectAppearance, mode: Mode }>()
const editor = createProjectEditor(props.initial)
const state = shallowRef(editor.getState())
onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))

function paletteChanged(event: Event) {
  editor.set({ palette: (event.target as HTMLSelectElement).value as Palette })
}

function fillChanged(event: Event) {
  editor.set(selectFill(state.value.draft, (event.target as HTMLSelectElement).value as Fill))
}

function colorChanged(key: 'start' | 'end', event: Event) {
  editor.set({ [key]: (event.target as HTMLInputElement).value })
}

const startOnly = ['start'] as const
const bothStops = ['start', 'end'] as const
</script>

<template>
  <div class="flint-appearance-grid">
    <form class="flint-project-form" novalidate @submit.prevent="editor.submit()">
      <div class="flint-field">
        <label for="flint-project-palette">{{ t('Project palette') }}</label>
        <select id="flint-project-palette" :value="state.draft.palette" :disabled="state.busy"
                :aria-invalid="!!state.errors.palette" :aria-describedby="state.errors.palette ? 'project-palette-error' : undefined"
                @change="paletteChanged">
          <option v-for="(name, key) in palettes" :key="key" :value="key">{{ name }}</option>
        </select>
        <p v-if="state.errors.palette" id="project-palette-error" class="flint-field-error">{{ localizedError(locale.language, state.errors.palette, state.errorCodes.palette) }}</p>
      </div>
      <div class="flint-field">
        <label for="flint-project-fill">{{ t('Primary button fill') }}</label>
        <select id="flint-project-fill" :value="state.draft.fill" :disabled="state.busy"
                :aria-invalid="!!state.errors.fill" :aria-describedby="state.errors.fill ? 'project-fill-error' : undefined"
                @change="fillChanged">
          <option v-for="(name, key) in fills" :key="key" :value="key">{{ t(name) }}</option>
        </select>
        <p v-if="state.errors.fill" id="project-fill-error" class="flint-field-error">{{ localizedError(locale.language, state.errors.fill, state.errorCodes.fill) }}</p>
      </div>
      <div v-if="state.draft.fill !== 'palette'" class="flint-color-stops">
        <div v-for="key in state.draft.fill === 'gradient' ? bothStops : startOnly" :key="key" class="flint-field">
          <label :for="'project-' + key">{{ t(key === 'start' ? 'Start color' : 'End color') }}</label>
          <input :id="'project-' + key" :value="state.draft[key]" placeholder="#123456" :disabled="state.busy"
                 :aria-invalid="!!state.errors[key]" :aria-describedby="state.errors[key] ? 'project-' + key + '-error' : undefined"
                 @input="colorChanged(key, $event)">
          <p v-if="state.errors[key]" :id="'project-' + key + '-error'" class="flint-field-error">{{ localizedError(locale.language, state.errors[key], state.errorCodes[key]) }}</p>
        </div>
      </div>
      <section v-if="state.conflict" class="flint-conflict" role="alert">
        <h3>{{ t('Project appearance changed') }}</h3>
        <p class="flint-conflict-summary">
          {{ t('The project now uses {appearance}. Your draft is still in the preview.', { appearance: describeProject(state.conflict, locale.language) }) }}
        </p>
        <div class="flint-actions">
          <button class="flint-button" type="button" :disabled="state.busy" @click="editor.submit(true)">
            {{ t('Apply draft to current revision') }}
          </button>
          <button class="flint-button flint-button-secondary" type="button" :disabled="state.busy" @click="editor.discard">
            {{ t('Use current settings') }}
          </button>
        </div>
      </section>
      <p v-else-if="state.message" :class="state.error ? 'flint-alert' : 'flint-status'" role="status">{{ localizedError(locale.language, t(state.message), state.code) }}</p>
      <div class="flint-actions">
        <button class="flint-button" type="submit" :disabled="state.busy || !!state.conflict">{{ t('Apply') }}</button>
        <button v-if="state.draft.fill !== 'palette'" class="flint-button flint-button-secondary" type="button"
                :disabled="state.busy" @click="editor.set(selectFill(state.draft, 'palette'))">{{ t('Use palette fill') }}</button>
      </div>
    </form>
    <AppearancePreview :project="state.draft" :mode="mode" />
  </div>
</template>
