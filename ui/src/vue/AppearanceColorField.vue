<script setup lang="ts">
import { computed } from 'vue'

import { validHexColor } from '../shared/appearance.ts'
import { useLocale } from './locale.ts'

const { t } = useLocale()
const props = defineProps<{
  id: string
  label: string
  picker: string
  value: string
  disabled: boolean
  error: string
  reset?: boolean
}>()
const emit = defineEmits<{ change: [value: string] }>()
const swatch = computed(() => validHexColor(props.value) ? props.value : undefined)

function change(event: Event) {
  const { value, type } = event.target as HTMLInputElement
  emit('change', type === 'color' ? value.toUpperCase() : value)
}
</script>

<template>
  <div class="flint-field">
    <label :for="id">{{ t(label) }}</label>
    <div class="flint-color-inputs">
      <span class="flint-color-picker" :data-custom-color="swatch ? '' : undefined" :style="{ backgroundColor: swatch }">
        <input type="color" :aria-label="t(picker)" :value="swatch ?? '#000000'" :disabled="disabled" @input="change">
      </span>
      <input :id="id" :value="value" :placeholder="reset ? t('From palette') : '#123456'" :disabled="disabled"
             :aria-invalid="!!error" :aria-describedby="error ? id + '-error' : undefined"
             spellcheck="false" autocomplete="off" @input="change">
      <button v-if="reset" class="flint-color-reset" type="button" :disabled="disabled || !value" @click="emit('change', '')">
        {{ t('Use palette color') }}
      </button>
    </div>
    <p v-if="error" :id="id + '-error'" class="flint-field-error">{{ error }}</p>
  </div>
</template>
