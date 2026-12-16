<script setup lang="ts">
import { gallerySection } from '../shared/gallerySections.ts'
import { useSectionEditor, useDraftGuard } from './composables.ts'
import { useLocale } from './locale.ts'
import Button from './Button.vue'

const props = defineProps<{ name: string; label: string; initial: string }>()
const { t } = useLocale()
const demo = gallerySection(props.name, props.initial, t('This field is required.'))
const { state, setValue, save, load, resolveConflict } = useSectionEditor(demo.initial, demo.options)
useDraftGuard(() => state.value.dirty || state.value.saving)
</script>

<template>
  <form class="flint-panel flint-section" :aria-label="label" @submit.prevent="save">
    <h2>{{ label }}</h2>
    <div class="flint-field">
      <label :for="name">{{ t('Draft') }}</label>
      <input :id="name" :value="String(state.values.value)" :readonly="state.stopped" @input="setValue('value', ($event.target as HTMLInputElement).value)"
             :aria-invalid="!!state.errors.value" :aria-describedby="state.errors.value ? name + '-error' : undefined" />
      <p v-if="state.errors.value" class="flint-field-error" role="alert" :id="name + '-error'">{{ state.errors.value }}</p>
    </div>
    <p role="status">{{ t('Saved value') }} · {{ state.section.values.value }}</p>
    <p v-if="state.message && !state.errors.value" role="alert">{{ t(state.message) }}</p>
    <div class="flint-gallery-buttons">
      <Button type="submit" :loading="state.saving" :disabled="!state.canSave">{{ t('Save') }}</Button>
      <Button variant="secondary" :loading="state.loading" :disabled="state.stopped || state.saving || state.dirty" @click="load">{{ t('Reload') }}</Button>
      <Button variant="secondary" :disabled="!state.canSave"
              @click="demo.simulateChange(); save()">{{ t('Simulate conflict') }}</Button>
    </div>
    <div v-if="state.conflict" role="alert">
      <p>{{ t('Current value') }} · {{ state.conflict.values.value }}</p>
      <div class="flint-gallery-buttons">
        <Button @click="resolveConflict(true)">{{ t('Keep my draft') }}</Button>
        <Button variant="secondary" @click="resolveConflict(false)">{{ t('Use current value') }}</Button>
      </div>
    </div>
  </form>
</template>
