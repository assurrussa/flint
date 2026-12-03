<script setup lang="ts">
import { primaryFillStyle, type Mode, type ProjectAppearance } from '../shared/appearance.ts'

import { useLocale } from './locale.ts'

const { t } = useLocale()

defineProps<{ project: ProjectAppearance, mode: Mode }>()
</script>

<template>
  <section class="flint-preview" data-flint-preview="" :data-palette="project.palette" :data-theme-mode="mode"
           :style="primaryFillStyle(project)" aria-labelledby="flint-preview-heading">
    <h3 id="flint-preview-heading">{{ t('Preview') }}</h3>
    <div class="flint-field">
      <label for="preview-name">{{ t('Name') }}</label>
      <input id="preview-name" :value="t('Office supplies')" readonly tabindex="-1">
    </div>
    <div class="flint-panel flint-table-wrap">
      <table class="flint-table">
        <thead><tr><th scope="col">{{ t('Name') }}</th><th scope="col">{{ t('Enabled') }}</th></tr></thead>
        <tbody><tr><td>{{ t('Office') }}</td><td>{{ t('Yes') }}</td></tr></tbody>
      </table>
    </div>
    <div class="flint-actions">
      <button class="flint-button" type="button" tabindex="-1">{{ t('Save') }}</button>
      <a href="#flint-preview-heading" tabindex="-1">{{ t('Example link') }}</a>
    </div>
  </section>
</template>
