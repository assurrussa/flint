<script setup lang="ts">
import { primaryFillStyle, type Mode, type ProjectAppearance } from '../shared/appearance.ts'

defineProps<{ project: ProjectAppearance, mode: Mode }>()
</script>

<template>
  <section class="flint-preview" data-flint-preview="" :data-palette="project.palette" :data-theme-mode="mode"
           :style="primaryFillStyle(project)" aria-labelledby="flint-preview-heading">
    <h3 id="flint-preview-heading">Preview</h3>
    <div class="flint-field">
      <label for="preview-name">Name</label>
      <input id="preview-name" value="Office supplies" readonly tabindex="-1">
    </div>
    <div class="flint-panel flint-table-wrap">
      <table class="flint-table">
        <thead><tr><th scope="col">Name</th><th scope="col">Enabled</th></tr></thead>
        <tbody><tr><td>Office</td><td>Yes</td></tr></tbody>
      </table>
    </div>
    <div class="flint-actions">
      <button class="flint-button" type="button" tabindex="-1">Save</button>
      <a href="#flint-preview-heading" tabindex="-1">Example link</a>
    </div>
  </section>
</template>
