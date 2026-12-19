<script setup lang="ts">
import { preventRepeatedEnter } from '../shared/navigation.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<{ open: boolean; count: number }>()
const emit = defineEmits<{ toggle: [] }>()
const { t } = useLocale()
</script>

<template>
  <button class="flint-button flint-button-secondary" type="button"
          :aria-expanded="open" :aria-label="t('Filters')" :title="t('Filters')" aria-controls="flint-list-filters" @keydown="preventRepeatedEnter"
          :aria-description="t('Active filters: {count}', { count })" @click="emit('toggle')">
    <Icon name="filters" /><span class="flint-tool-text">{{ t('Filters') }}</span>
    <span v-if="count" class="flint-filter-count" aria-hidden="true">{{ count }}</span>
  </button>
</template>
