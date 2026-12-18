<script setup lang="ts">
import { computed, ref, useId } from 'vue'

import { appearanceStyle, modes, type PreviewMode, type ProjectAppearance } from '../shared/appearance.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const { t } = useLocale()
const props = defineProps<{ project: ProjectAppearance }>()

const previewModes = ['light', 'dark'] as const
const mode = defineModel<PreviewMode>('mode', { default: 'light' })
const heading = useId()
const phone = ref(false)
const style = computed(() => appearanceStyle(props.project))
</script>

<template>
  <section class="flint-previews" :data-device="phone ? 'phone' : 'desktop'" :aria-labelledby="heading">
    <div class="flint-previews-heading">
      <div>
        <h3 :id="heading">{{ t('Preview') }}</h3>
        <p class="flint-field-hint">{{ t('Compare the light and dark modes before applying changes.') }}</p>
      </div>
      <div class="flint-preview-devices" role="group" :aria-label="t('Preview device')">
        <button type="button" :aria-pressed="!phone" @click="phone = false">{{ t('Desktop') }}</button>
        <button type="button" :aria-pressed="phone" @click="phone = true">{{ t('Phone') }}</button>
      </div>
      <div class="flint-preview-modes" role="group" :aria-label="t('Preview color mode')">
        <button v-for="key in previewModes" :key="key" type="button" :aria-pressed="mode === key" @click="mode = key">
          {{ t(modes[key]) }}
        </button>
      </div>
    </div>
    <div class="flint-preview-pair" :data-preview-mode="mode">
      <section v-for="key in previewModes" :key="key" class="flint-preview" data-flint-preview="" :data-palette="project.palette"
               :data-theme-mode="key" :style="style" :aria-label="t(modes[key])">
        <h4>{{ t(modes[key]) }}<Icon :name="key === 'light' ? 'sun' : 'moon'" /></h4>
        <div class="flint-preview-content"><div class="flint-preview-nav" aria-hidden="true"><i /><i /><i /></div>
          <div class="flint-preview-field">
            <strong>{{ t('Name') }}</strong>
            <span class="flint-preview-input">Signal Lamp</span>
            <div class="flint-preview-actions">
              <span class="flint-preview-link">{{ t('Sample link') }}</span>
              <span class="flint-button">{{ t('Sample button') }}</span>
            </div>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>
