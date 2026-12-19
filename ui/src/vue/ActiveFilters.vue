<script setup lang="ts">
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
              :aria-label="t('Remove filter {name}', { name: filter.label })" :aria-description="filter.value || undefined"
              :aria-disabled="busy"
              @keydown="preventRepeatedEnter" @click="emit('remove', filter.key, index)">
        <span>{{ filter.label }}<template v-if="filter.value"> · <strong>{{ filter.value }}</strong></template></span>
        <Icon name="close" />
      </button>
    </div>
    <button v-if="!filtersOpen" class="flint-filter-reset" type="button"
      @keydown="preventRepeatedEnter" :aria-disabled="busy"
      @click="emit('reset')">{{ t('Reset filters') }}</button>
  </div>
</template>
