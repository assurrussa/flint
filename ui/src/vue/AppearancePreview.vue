<script setup lang="ts">
import { computed, ref, useId } from 'vue'

import { appearanceStyle, modes, type PreviewMode, type ProjectAppearance } from '../shared/appearance.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const { t } = useLocale()
const props = defineProps<{ project: ProjectAppearance }>()

const previewModes = ['light', 'dark'] as const
const mode = ref<PreviewMode>('light')
const heading = useId()
const style = computed(() => appearanceStyle(props.project))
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
               :data-theme-mode="key" :style="style" :aria-label="t(modes[key])">
        <h4>{{ t(modes[key]) }}</h4>
        <div class="flint-preview-window">
          <aside class="flint-preview-menu" aria-hidden="true">
            <span class="flint-preview-brand"><span>F</span>Flint</span>
            <span><Icon name="home" />{{ t('Home') }}</span>
            <span class="flint-preview-active"><Icon name="grid" />{{ t('Categories') }}</span>
            <span><Icon name="settings" />{{ t('Settings') }}</span>
          </aside>
          <div class="flint-preview-shell">
            <div class="flint-preview-topbar" aria-hidden="true">
              <Icon name="sidebar" />
              <span><Icon name="search" /><span class="flint-preview-avatar">D</span></span>
            </div>
            <div class="flint-preview-content">
              <div class="flint-preview-breadcrumb" aria-hidden="true">{{ t('Home') }}<Icon name="chevron" />{{ t('Categories') }}</div>
              <div class="flint-preview-toolbar">
                <strong>{{ t('Categories') }}</strong>
                <span class="flint-button">{{ t('Create') }}</span>
              </div>
              <div class="flint-preview-filter" role="group" :aria-label="t('Preview category filters')">
                <span class="flint-preview-input"><Icon name="search" />{{ t('Search by name') }}</span>
                <span class="flint-preview-input">{{ t('Enabled') }}<Icon name="down" /></span>
                <span class="flint-preview-action-secondary">{{ t('Filter') }}</span>
              </div>
              <div class="flint-panel flint-table-wrap">
                <table class="flint-table">
                  <thead><tr><th scope="col">{{ t('Name') }}</th><th scope="col">{{ t('Enabled') }}</th></tr></thead>
                  <tbody>
                    <tr><td><span class="flint-preview-link">{{ t('Office supplies') }}</span></td><td><span class="flint-preview-status">{{ t('Yes') }}</span></td></tr>
                    <tr><td><span class="flint-preview-link">{{ t('Office') }}</span></td><td><span class="flint-preview-status" data-inactive="">{{ t('No') }}</span></td></tr>
                  </tbody>
                </table>
              </div>
            </div>
          </div>
        </div>
      </section>
    </div>
  </section>
</template>
