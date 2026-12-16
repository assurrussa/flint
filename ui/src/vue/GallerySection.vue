<script setup lang="ts">
import { ref, watch } from 'vue'
import { gallerySection } from '../shared/gallerySections.ts'
import { useSectionEditor, useDraftGuard } from './composables.ts'
import { useLocale } from './locale.ts'
import Button from './Button.vue'

const props = defineProps<{ name: string; label: string; initial: string }>()
const { t } = useLocale()
const demo = gallerySection(props.name, props.initial, t('This field is required.'))
const { state, setValue, save, load, resolveConflict } = useSectionEditor(demo.initial, demo.options)
const input = ref<HTMLInputElement>()
useDraftGuard(() => state.value.dirty || state.value.saving)
watch(() => state.value.conflict || state.value.errors.value, problem => {
  if (problem) input.value?.focus()
}, { flush: 'post' })
function resolve(keep: boolean) {
  resolveConflict(keep)
  input.value?.focus()
}
</script>

<template>
  <form class="flint-panel flint-section" :aria-label="label" @submit.prevent="save">
    <h2>{{ label }}</h2>
    <div class="flint-field">
      <label :for="name">{{ t('Draft') }}</label>
      <input :id="name" ref="input" :value="String(state.values.value)" :readonly="state.stopped" @input="setValue('value', ($event.target as HTMLInputElement).value)"
             :aria-invalid="!!state.errors.value" :aria-describedby="state.errors.value ? name + '-error' : state.conflict ? name + '-conflict' : undefined" />
      <p v-if="state.errors.value" class="flint-field-error" role="alert" :id="name + '-error'">{{ state.errors.value }}</p>
    </div>
    <p class="flint-gallery-saved" role="status">{{ t('Saved value') }} · {{ state.section.values.value }}</p>
    <p v-if="state.message && !state.errors.value" role="alert">{{ t(state.message) }}</p>
    <div class="flint-gallery-buttons">
      <Button type="submit" :loading="state.saving" :disabled="!state.canSave">{{ t('Save') }}</Button>
      <Button variant="secondary" :loading="state.loading" :disabled="state.stopped || state.saving || state.dirty" @click="load">{{ t('Reload') }}</Button>
      <Button variant="secondary" :disabled="!state.canSave"
              @click="demo.simulateChange(); save()">{{ t('Simulate conflict') }}</Button>
    </div>
    <div v-if="state.conflict" class="flint-alert" data-tone="warning" role="alert">
      <div :id="name + '-conflict'"><strong>{{ t('Section changed') }}</strong> · {{ t('Current value') }} · {{ state.conflict.values.value }}</div>
      <div class="flint-gallery-buttons">
        <Button @click="resolve(true)">{{ t('Keep my draft') }}</Button>
        <Button variant="secondary" @click="resolve(false)">{{ t('Use current value') }}</Button>
      </div>
    </div>
  </form>
</template>
