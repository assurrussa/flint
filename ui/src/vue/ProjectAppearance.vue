<script setup lang="ts">
import { onScopeDispose, shallowRef, useId } from 'vue'

import {
  describeProject, fills, invalidColorMessage, palettes, selectFill, validHexColor,
  type Fill, type ProjectEditor,
} from '../shared/appearance.ts'
import { localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import AppearancePreview from './AppearancePreview.vue'

const { t, locale } = useLocale()
const { editor } = defineProps<{ editor: ProjectEditor }>()
const id = useId()
const state = shallowRef(editor.getState())
onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))

function fillChanged(event: Event) {
  editor.set(selectFill(state.value.draft, (event.target as HTMLSelectElement).value as Fill))
}

function colorChanged(key: 'start' | 'end', event: Event) {
  const { value, type } = event.target as HTMLInputElement
  editor.set({ [key]: type === 'color' ? value.toUpperCase() : value })
}

function colorError(key: 'start' | 'end') {
  const { invalidColors, errors, errorCodes } = state.value
  return invalidColors[key] ? t(invalidColorMessage) : localizedError(locale.value.language, errors[key], errorCodes[key])
}

const startOnly = ['start'] as const
const bothStops = ['start', 'end'] as const
</script>

<template>
  <div class="flint-appearance-grid">
    <form class="flint-project-form" novalidate @submit.prevent="editor.submit()">
      <fieldset class="flint-palette-field" :disabled="state.busy"
                :aria-describedby="state.errors.palette ? id + '-palette-error' : undefined">
        <legend>{{ t('Project palette') }}</legend>
        <div class="flint-palette-choices">
          <label v-for="(name, key) in palettes" :key="key" class="flint-palette-choice">
            <input class="flint-palette-radio" type="radio" :name="id + '-palette'" :value="key"
                   :checked="state.draft.palette === key" @change="editor.set({ palette: key })">
            <span class="flint-palette-card">
              <span class="flint-palette-swatch" :data-palette="key" data-theme-mode="light" aria-hidden="true">
                <span class="flint-palette-swatch-menu"><span /></span>
                <span class="flint-palette-swatch-button" />
              </span>
              <span class="flint-palette-name">{{ name }}<span class="flint-palette-check" aria-hidden="true">✓</span></span>
            </span>
          </label>
        </div>
        <p v-if="state.errors.palette" :id="id + '-palette-error'" class="flint-field-error">
          {{ localizedError(locale.language, state.errors.palette, state.errorCodes.palette) }}
        </p>
      </fieldset>
      <div class="flint-field">
        <label :for="id + '-fill'">{{ t('Primary button fill') }}</label>
        <select :id="id + '-fill'" :value="state.draft.fill" :disabled="state.busy"
                :aria-invalid="!!state.errors.fill" :aria-describedby="state.errors.fill ? id + '-fill-error' : undefined"
                @change="fillChanged">
          <option v-for="(name, key) in fills" :key="key" :value="key">{{ t(name) }}</option>
        </select>
        <p v-if="state.errors.fill" :id="id + '-fill-error'" class="flint-field-error">
          {{ localizedError(locale.language, state.errors.fill, state.errorCodes.fill) }}
        </p>
      </div>
      <div v-if="state.draft.fill !== 'palette'" class="flint-color-stops">
        <div v-for="key in state.draft.fill === 'gradient' ? bothStops : startOnly" :key="key" class="flint-field">
          <label :for="id + '-' + key">{{ t(key === 'start' ? 'Start color' : 'End color') }}</label>
          <div class="flint-color-inputs">
            <input type="color" :aria-label="t(key === 'start' ? 'Pick start color' : 'Pick end color')"
                   :value="validHexColor(state.draft[key]) ? state.draft[key] : '#000000'" :disabled="state.busy"
                   @input="colorChanged(key, $event)">
            <input :id="id + '-' + key" :value="state.draft[key]" placeholder="#123456" :disabled="state.busy"
                   :aria-invalid="!!colorError(key)" :aria-describedby="colorError(key) ? id + '-' + key + '-error' : undefined"
                   @input="colorChanged(key, $event)">
          </div>
          <p v-if="colorError(key)" :id="id + '-' + key + '-error'" class="flint-field-error">{{ colorError(key) }}</p>
        </div>
      </div>
      <section v-if="state.conflict" class="flint-conflict" role="alert">
        <h3>{{ t('Project appearance changed') }}</h3>
        <p class="flint-conflict-summary">
          {{ t('The project now uses {appearance}. Your draft is still in the preview.', { appearance: describeProject(state.conflict, locale.language) }) }}
        </p>
        <div class="flint-actions">
          <button class="flint-button" type="button" :disabled="state.busy || state.invalidColors.start || state.invalidColors.end"
                  @click="editor.submit(true)">
            {{ t('Apply draft to current revision') }}
          </button>
          <button class="flint-button flint-button-secondary" type="button" :disabled="state.busy" @click="editor.discard">
            {{ t('Use current settings') }}
          </button>
        </div>
      </section>
      <p v-else-if="state.message" :class="state.error ? 'flint-alert' : 'flint-status'" role="status">{{ localizedError(locale.language, t(state.message), state.code) }}</p>
      <div class="flint-actions">
        <button class="flint-button" type="submit"
                :disabled="state.busy || !!state.conflict || !state.dirty || state.invalidColors.start || state.invalidColors.end">{{ t('Apply') }}</button>
        <button class="flint-button flint-button-secondary" type="button" :disabled="state.busy || (!state.dirty && !state.conflict)"
                @click="editor.discard">{{ t('Cancel') }}</button>
      </div>
    </form>
    <AppearancePreview :project="state.draft" />
  </div>
</template>
