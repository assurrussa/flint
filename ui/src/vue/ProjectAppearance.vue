<script setup lang="ts">
import { computed, nextTick, ref, shallowRef, useId, watch } from 'vue'

import {
  appearanceErrorTarget, backgroundIntensity, buttonFills, fillSource, invalidColorMessage, modes, palettes, selectBackground, selectFill,
  type PreviewMode, type ProjectEditor,
} from '../shared/appearance.ts'
import { localizedError } from '../shared/locale.ts'
import { reloadSettingsDraft } from '../shared/settingsDraft.ts'
import AppearanceColorField from './AppearanceColorField.vue'
import AppearanceFillField from './AppearanceFillField.vue'
import DesignControls from './DesignControls.vue'
import SurfaceControls from './SurfaceControls.vue'
import AppearancePreview from './AppearancePreview.vue'
import GradientControls from './GradientControls.vue'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const { t, locale } = useLocale()
const props = defineProps<{ editor: ProjectEditor }>()
const id = useId()
const state = shallowRef(props.editor.getState())
watch(() => props.editor, (editor, _, cleanup) => {
  state.value = editor.getState()
  cleanup(editor.subscribe(() => { state.value = editor.getState() }))
}, { immediate: true })

const previewModes = ['light', 'dark'] as const
const mode = ref<PreviewMode>('light')
const busy = computed(() => state.value.busy || Boolean(state.value.unconfirmed))
watch(() => state.value.errors, async errors => {
  const target = appearanceErrorTarget(errors, id)
  if (!target) return
  if (target.mode) mode.value = target.mode
  await nextTick()
  document.getElementById(target.id)?.focus()
})
const modeOptions = computed(() => state.value.draft[mode.value])
const background = computed(() => modeOptions.value?.background)
const intensity = computed(() => background.value && backgroundIntensity(background.value, mode.value))
const intensityID = id + '-background-intensity'
const intensityError = computed(() => fieldError(`${mode.value}.background.intensity`))
const invalid = computed(() => Object.values(state.value.invalidColors).some(Boolean))
const otherModeWithError = computed(() => previewModes.find(key => key !== mode.value &&
  (Object.entries(state.value.invalidColors).some(([field, active]) => active && field.startsWith(key + '.')) ||
   Object.entries(state.value.errors).some(([field, message]) => !!message && field.startsWith(key + '.')))))

function fieldError(key: keyof typeof state.value.errors) {
  const { errors, errorCodes, errorParams } = state.value
  return localizedError(locale.value.language, errors[key], errorCodes[key], errorParams[key])
}

function colorError(key: keyof typeof state.value.invalidColors) {
  return state.value.invalidColors[key] ? t(invalidColorMessage) : fieldError(key)
}

function backgroundColorChanged(key: 'start' | 'end', value: string) {
  if (background.value) props.editor.setMode(mode.value, { background: { ...background.value, [key]: value } })
}

function intensityChanged(event: Event) {
  if (!background.value || !(event.currentTarget instanceof HTMLInputElement)) return
  props.editor.setMode(mode.value, { background: { ...background.value, intensity: event.currentTarget.valueAsNumber } })
}

const startOnly = ['start'] as const
const bothStops = ['start', 'end'] as const
</script>

<template>
  <div class="flint-appearance-grid">
    <form class="flint-project-form" novalidate @submit.prevent="editor.submit()">
      <fieldset class="flint-palette-field" :disabled="busy"
                :aria-describedby="state.errors.palette ? id + '-palette-error' : undefined">
        <legend>{{ t('Project palette') }}<span aria-hidden="true">{{ palettes[state.draft.palette] }}</span></legend>
        <p class="flint-field-hint">{{ t('Choose a palette for both light and dark modes.') }}</p>
        <div class="flint-palette-choices">
          <label v-for="(name, key) in palettes" :key="key" class="flint-palette-choice">
            <input :id="state.draft.palette === key ? id + '-palette' : undefined"
                   class="flint-palette-radio" type="radio" :name="id + '-palette'" :value="key"
                   :aria-invalid="!!state.errors.palette" :aria-describedby="state.errors.palette ? id + '-palette-error' : undefined"
                   :checked="state.draft.palette === key" @change="editor.set({ palette: key })">
            <span class="flint-palette-card">
              <span class="flint-palette-swatch" :data-palette="key" aria-hidden="true">
                <span v-for="sample in previewModes" :key="sample" :data-theme-mode="sample" />
              </span>
              <span class="flint-palette-name">{{ name }}<span class="flint-palette-check" aria-hidden="true"><Icon name="check" /></span></span>
            </span>
          </label>
        </div>
        <p v-if="state.errors.palette" :id="id + '-palette-error'" class="flint-field-error">{{ fieldError('palette') }}</p>
      </fieldset>

      <fieldset class="flint-primary-colors" :disabled="busy">
        <legend>{{ t('Primary button fill') }}</legend>
        <div class="flint-fill-options">
          <label v-for="(name, fill) in buttonFills" :key="fill">
            <input type="radio" :name="id + '-fill'" :value="fill" :checked="state.draft.fill === fill"
                   :id="state.draft.fill === fill ? id + '-fill' : undefined"
                   :aria-invalid="!!state.errors.fill" :aria-describedby="state.errors.fill ? id + '-fill-error' : undefined"
                   @change="editor.set(selectFill(state.draft, fill))">
            <span>{{ t(name) }}</span>
          </label>
        </div>
        <p v-if="state.errors.fill" :id="id + '-fill-error'" class="flint-field-error">{{ fieldError('fill') }}</p>
        <p class="flint-field-hint">{{ t(fillSource(state.draft, mode), { palette: palettes[state.draft.palette] }) }}</p>
        <div v-if="state.draft.fill !== 'palette'" class="flint-color-stops">
          <AppearanceColorField v-for="key in state.draft.fill === 'gradient' ? bothStops : startOnly" :key="key"
                                :id="id + '-' + key" :value="state.draft[key]" :disabled="busy"
                                :label="key === 'start' ? 'Start color' : 'End color'"
                                :picker="key === 'start' ? 'Pick start color' : 'Pick end color'"
                                :error="colorError(key)" @change="value => editor.set({ [key]: value })" />
        </div>
        <GradientControls :editor="editor" :draft="state.draft" :mode="mode" />
      </fieldset>

      <AppearancePreview v-model:mode="mode" :project="state.draft" />

      <div class="flint-project-fields">
        <fieldset class="flint-mode-colors" :disabled="busy">
          <legend>{{ t('Mode colors') }}</legend>
          <p class="flint-field-hint">{{ t('Links use the first button color or the theme accent unless you select a link color. Flint adjusts the tone for contrast.') }}</p>
          <div class="flint-mode-options" role="group" :aria-label="t('Colors for mode')">
            <button v-for="key in previewModes" :key="key" type="button" :aria-pressed="mode === key" @click="mode = key">
              <Icon :name="key === 'light' ? 'sun' : 'moon'" />{{ t(modes[key]) }}
            </button>
          </div>
          <p v-if="otherModeWithError" class="flint-field-error" role="status">
            {{ t('Check colors in {mode} mode.', { mode: t(modes[otherModeWithError]) }) }}
          </p>
          <div class="flint-color-stops">
            <AppearanceColorField :id="id + '-accent'" label="Accent color" picker="Pick accent color" :value="modeOptions?.accent ?? ''"
                                  :disabled="busy" :error="colorError(`${mode}.accent`)" reset
                                  @change="value => editor.setMode(mode, { accent: value })" />
            <AppearanceColorField :id="id + '-link'" label="Link color" picker="Pick link color" :value="modeOptions?.link ?? ''"
                                  :disabled="busy" :error="colorError(`${mode}.link`)" reset
                                  @change="value => editor.setMode(mode, { link: value })" />
          </div>
          <button class="flint-color-reset flint-mode-reset" type="button"
                  :disabled="busy || (!modeOptions?.accent && !modeOptions?.link)"
                  @click="editor.reset(mode)">
            {{ t('Reset accent and link') }}
          </button>
          <div class="flint-background-controls">
            <AppearanceFillField :id="id + '-background-fill'" label="Page background" :value="background?.fill ?? 'palette'"
                                 :disabled="busy" :error="fieldError(`${mode}.background.fill`)"
                                 @change="fill => editor.setMode(mode, { background: selectBackground(state.draft, mode, fill) })" />
            <template v-if="background && background.fill !== 'palette'">
              <div class="flint-color-stops">
                <AppearanceColorField v-for="key in background.fill === 'gradient' ? bothStops : startOnly" :key="key"
                                      :id="id + '-background-' + key" :value="background[key]" :disabled="busy"
                                      :label="background.fill === 'solid' ? 'Background color' : key === 'start' ? 'Background start color' : 'Background end color'"
                                      :picker="background.fill === 'solid' ? 'Pick background color' : key === 'start' ? 'Pick background start color' : 'Pick background end color'"
                                      :error="colorError(`${mode}.background.${key}`)" @change="value => backgroundColorChanged(key, value)" />
              </div>
              <div class="flint-background-intensity">
                <label :for="intensityID">{{ t('Background intensity') }}</label>
                <span aria-hidden="true">{{ intensity }}%</span>
                <input :id="intensityID" type="range" min="0" max="100" step="1" :value="intensity"
                       :aria-valuetext="intensity + '%'" :aria-invalid="!!intensityError"
                       :aria-describedby="intensityID + (intensityError ? '-error' : '-hint')"
                       @input="intensityChanged">
                <p v-if="intensityError" :id="intensityID + '-error'" class="flint-field-error">{{ intensityError }}</p>
                <p :id="intensityID + '-hint'" class="flint-field-hint">
                  {{ t('Lower intensity softens the background without changing your chosen colors.') }}
                </p>
              </div>
            </template>
            <button class="flint-color-reset" type="button" :disabled="busy || !background || background.fill === 'palette'"
                    @click="editor.resetBackground(mode)">
              {{ t('Reset background') }}
            </button>
          </div>
          <SurfaceControls :editor="editor" :mode="mode" :draft="state.draft" />
        </fieldset>

        <DesignControls :editor="editor" :draft="state.draft" :busy="busy" />
      </div>
      <p v-if="invalid" class="flint-field-error" role="status">{{ t('Fix the highlighted colors before applying.') }}</p>
      <section v-if="state.conflict" class="flint-conflict" role="alert">
        <h3>{{ t('Project appearance changed') }}</h3>
        <p class="flint-conflict-summary">
          {{ t('The project appearance was updated. Your draft is still in the preview.') }}
        </p>
        <div class="flint-actions">
          <button class="flint-button" type="button" :disabled="busy || invalid" @click="editor.submit(true)">
            {{ t('Apply draft to current revision') }}
          </button>
          <button class="flint-button flint-button-secondary" type="button" :disabled="busy" @click="editor.discardChanges">
            {{ t('Use current settings') }}
          </button>
        </div>
      </section>
      <p v-else-if="state.message" :class="state.error ? 'flint-alert' : 'flint-status'" role="status">{{ localizedError(locale.language, t(state.message), state.code) }}</p>
      <div class="flint-actions">
        <button class="flint-button" type="submit" :disabled="busy || !!state.conflict || !state.dirty || invalid">{{ t('Apply') }}</button>
        <button class="flint-button flint-button-secondary" type="button" :disabled="busy || (!state.dirty && !state.conflict)"
                @click="editor.discardChanges">{{ t('Cancel') }}</button>
        <button class="flint-color-reset flint-reset-appearance" type="button" :disabled="busy"
                @click="editor.reset()">
          {{ t('Reset appearance') }}
        </button>
        <button v-if="state.unconfirmed" class="flint-button flint-button-secondary" type="button" @click="reloadSettingsDraft">
          {{ t('Reload current settings') }}
        </button>
      </div>
    </form>
  </div>
</template>
