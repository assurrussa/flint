<script setup lang="ts">
import { computed, ref, useId } from 'vue'

import { grantExpiry, grantPresets, type GrantLifetime } from '../shared/mcpSettings.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{ policy: GrantLifetime }>()
const { t, locale } = useLocale()
const id = useId()
const value = ref<number | string>(props.policy.defaultDays)
const expires = computed(() => grantExpiry(String(value.value), props.policy, locale.value.language))
</script>

<template>
  <div class="flint-field">
    <label :for="id">{{ t('Access duration in days') }}</label>
    <div class="flint-actions">
      <input :id="id" v-model="value" type="number" name="days" required min="1" :max="policy.maxDays" step="1">
      <button v-for="days in grantPresets(policy)" :key="days" type="button" class="flint-button flint-button-secondary"
        :aria-pressed="Number(value) === days" @click="value = days">{{ days }}</button>
    </div>
    <p class="flint-field-hint" aria-live="polite">{{ expires
      ? t('Expires {time}', { time: expires }) : t('Enter 1 to {max} days.', { max: policy.maxDays }) }}</p>
  </div>
</template>
