<script setup lang="ts">
import { ref, useId } from 'vue'

import { modes, primaryFillStyle, type ProjectAppearance } from '../shared/appearance.ts'
import { useLocale } from './locale.ts'

const { t } = useLocale()
defineProps<{ project: ProjectAppearance }>()

const previewModes = ['light', 'dark'] as const
const mode = ref<(typeof previewModes)[number]>('light')
const heading = useId()
</script>

<template>
  <section class="flint-previews" :aria-labelledby="heading">
    <div class="flint-previews-heading">
      <h3 :id="heading">{{ t('Preview') }}</h3>
      <div class="flint-preview-modes" role="group" :aria-label="t('Preview color mode')">
        <button v-for="key in previewModes" :key="key" type="button" :aria-pressed="mode === key" @click="mode = key">
          {{ t(modes[key]) }}
        </button>
      </div>
    </div>
    <div class="flint-preview-pair" :data-preview-mode="mode">
      <section v-for="key in previewModes" :key="key" class="flint-preview" data-flint-preview="" :data-palette="project.palette"
               :data-theme-mode="key" :style="primaryFillStyle(project)" :aria-label="t(modes[key])">
        <h4>{{ t(modes[key]) }}</h4>
        <div class="flint-preview-window">
          <div class="flint-preview-menu" aria-hidden="true">
            <span>Flint</span>
            <span class="flint-preview-active">{{ t('Categories') }}</span>
          </div>
          <div class="flint-preview-content">
            <div class="flint-preview-toolbar">
              <strong>{{ t('Categories') }}</strong>
              <span class="flint-button">{{ t('Create') }}</span>
            </div>
            <div class="flint-panel flint-table-wrap">
              <table class="flint-table">
                <thead><tr><th scope="col">{{ t('Name') }}</th><th scope="col">{{ t('Enabled') }}</th></tr></thead>
                <tbody><tr><td><span class="flint-preview-link">{{ t('Office supplies') }}</span></td><td>{{ t('Yes') }}</td></tr></tbody>
              </table>
            </div>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>
