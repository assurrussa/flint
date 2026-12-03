<script setup lang="ts">
import { fills, type Fill } from '../shared/appearance.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const { t } = useLocale()
defineProps<{ id: string, label: string, value: Fill, disabled: boolean, error: string }>()
const emit = defineEmits<{ change: [value: Fill] }>()
</script>

<template>
  <div class="flint-field">
    <label :for="id">{{ t(label) }}</label>
    <div class="flint-theme-select">
      <select :id="id" :value="value" :disabled="disabled" :aria-invalid="!!error"
              :aria-describedby="error ? id + '-error' : undefined"
              @change="emit('change', ($event.target as HTMLSelectElement).value as Fill)">
        <option v-for="(name, key) in fills" :key="key" :value="key">{{ t(name) }}</option>
      </select>
      <Icon name="down" />
    </div>
    <p v-if="error" :id="id + '-error'" class="flint-field-error">{{ error }}</p>
  </div>
</template>
