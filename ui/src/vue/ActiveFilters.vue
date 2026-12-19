<script setup lang="ts">
import { clearFiltersPath } from '../shared/icons.ts'
import { preventRepeatedEnter } from '../shared/navigation.ts'
import '../shared/activeFilters.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

defineProps<{
  activeFilters: { key: string, label: string, value: string }[]
  filtersOpen: boolean
  busy: boolean
}>()
const emit = defineEmits<{ reset: []; remove: [key: string, index: number] }>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-filter-strip">
    <div class="flint-active-filters" role="group" :aria-label="t('Active filters')">
      <button v-for="(filter, index) in activeFilters" :key="filter.key" type="button"
              :aria-label="t('Remove filter {name}', { name: filter.label }) + (filter.value ? ' · ' + filter.value : '')"
              :aria-disabled="busy"
              @keydown="preventRepeatedEnter" @click="emit('remove', filter.key, index)">
        <span>{{ filter.label }}<template v-if="filter.value">{{ ' ' }}<span class="flint-filter-separator">· </span><strong>{{ filter.value }}</strong></template></span>
        <Icon name="close" />
      </button>
    </div>
    <button v-if="!filtersOpen" class="flint-filter-reset" type="button"
      :aria-label="t('Reset filters')" :title="t('Reset filters')" :aria-disabled="busy"
      @keydown="preventRepeatedEnter" @click="emit('reset')">
      <svg viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path :d="clearFiltersPath" /></svg>
      <span>{{ t('Reset filters') }}</span>
    </button>
  </div>
</template>
