<script setup lang="ts">
import type { ProjectAppearance, ProjectEditor } from '../shared/appearance.ts'
import { designChoices, designLabels, presets } from '../shared/display.ts'
import { useLocale } from './locale.ts'

const { t } = useLocale()
defineProps<{ draft: ProjectAppearance, editor: ProjectEditor, busy: boolean }>()
</script>

<template>
  <fieldset class="flint-display" :disabled="busy">
    <legend>{{ t('Interface style') }}</legend>
    <div class="flint-style-presets">
      <button v-for="{name,settings} in presets" :key="name" type="button" class="flint-button flint-button-secondary"
        @click="editor.set({ light: {}, dark: {}, fill: 'palette', start: '', end: '', ...settings })">{{ t(name) }}</button>
    </div>
    <div class="flint-display-options">
      <label v-for="(choices,k) in designChoices" :key="k" class="flint-field">
        {{ t(designLabels[k]) }}
        <select :value="draft.design?.[k] ?? ''" @change="editor.set({ design: { ...draft.design, [k]: ($event.target as HTMLSelectElement).value || undefined } })">
          <option value="">{{ t('Default') }}</option>
          <option v-for="(name,key) in choices" :key="key" :value="key">{{ t(name) }}</option>
        </select>
      </label>
    </div>
  </fieldset>
</template>
