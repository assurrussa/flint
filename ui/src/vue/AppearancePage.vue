<script setup lang="ts">
import { onScopeDispose, shallowRef, watch } from 'vue'

import { appearanceURL, currentAppearance, palettes } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import AppearancePreview from './AppearancePreview.vue'
import ModeSelect from './ModeSelect.vue'
import ProjectAppearance from './ProjectAppearance.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
watch(() => props.appearance, currentAppearance.receive, { immediate: true })

const live = shallowRef(currentAppearance.getState())
onScopeDispose(currentAppearance.subscribe(() => { live.value = currentAppearance.getState() }))
</script>

<template>
  <Shell :appearance="appearance" :navigation="navigation" :home-url="homeUrl" title="Appearance" :active="appearanceURL">
    <header class="flint-heading"><h1>Appearance</h1></header>
    <div class="flint-appearance">
      <section class="flint-panel flint-section" aria-labelledby="personal-settings">
        <h2 id="personal-settings">Personal settings</h2>
        <ModeSelect label="Personal color mode" />
      </section>
      <section class="flint-panel flint-section" aria-labelledby="project-settings">
        <h2 id="project-settings">Project appearance</h2>
        <ProjectAppearance v-if="live.canEditProject" :initial="live.project" :mode="live.mode" />
        <div v-else class="flint-appearance-grid">
          <p>Current palette is {{ palettes[live.project.palette] }}.</p>
          <AppearancePreview :project="live.project" :mode="live.mode" />
        </div>
      </section>
    </div>
  </Shell>
</template>
