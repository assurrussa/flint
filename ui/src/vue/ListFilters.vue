<script setup lang="ts">
import { ref, watch } from 'vue'

import { parseMultiFilter, toggleChecked, trashMode, type ListFilter } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { preventRepeatedEnter } from '../shared/navigation.ts'
import { isRangeFilterKind, parseRange } from '../shared/temporal.ts'
import ChoicePicker from './ChoicePicker.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{
  fields: ListFilter[]
  filters?: Record<string, string>
  count: number
  open: boolean
  busy: boolean
}>()
const emit = defineEmits<{ apply: [event: Event]; reset: [] }>()
const { locale, t } = useLocale()

// A locale or loading-state update must not write applied values over a draft.
const filterDraft = ref<Record<string, string>>({})
const multiDraft = ref<Record<string, string[]>>({})
const rangeDraft = ref<Record<string, { from: string, to: string }>>({})
watch(() => JSON.stringify(props.filters), () => {
  filterDraft.value = Object.fromEntries(props.fields.map(({ key, kind }) => {
    const raw = props.filters?.[key] ?? ''
    return [key, key === 'deleted' && kind === 'select' ? trashMode(raw) : raw]
  }))
  multiDraft.value = Object.fromEntries(props.fields.filter(({ kind }) => kind === 'multiselect')
    .map(({ key }) => [key, parseMultiFilter(props.filters?.[key])]))
  rangeDraft.value = Object.fromEntries(props.fields.filter(({ kind }) => isRangeFilterKind(kind))
    .map(({ key }) => [key, parseRange(props.filters?.[key])]))
}, { immediate: true })
</script>

<template>
  <form id="flint-list-filters" @keydown="preventRepeatedEnter" :key="JSON.stringify(filters)" class="flint-filters"
        :hidden="!open" @submit.prevent="emit('apply', $event)">
    <slot />
    <div class="flint-filter-fields">
      <template v-for="field in fields" :key="field.key">
        <label v-if="field.kind === 'toggle'" class="flint-filter-toggle" :data-flint-tooltip="field.tooltip && t(field.tooltip)">
          <input :id="'filter-' + field.key" :name="'filter.' + field.key" type="checkbox"
                 value="true" :checked="toggleChecked(filters?.[field.key], field.defaultChecked)">
          {{ localized(locale.language, field.label, field.labels) }}
        </label>
        <div v-else-if="isRangeFilterKind(field.kind)" class="flint-field" :data-flint-tooltip="field.tooltip && t(field.tooltip)">
          <label :for="'filter-' + field.key + '-from'">{{ localized(locale.language, field.label, field.labels) }}</label>
          <div class="flint-range-filter">
            <input :id="'filter-' + field.key + '-from'" :name="'filter.' + field.key + '.from'"
                   :type="field.kind === 'date_range' ? 'date' : 'text'"
                   :inputmode="field.kind === 'int_range' ? 'numeric' : field.kind === 'decimal_range' || field.kind === 'number_range' ? 'decimal' : undefined"
                   :placeholder="t('From')" :aria-label="localized(locale.language, field.label, field.labels) + ' — ' + t('From')"
                   v-model="rangeDraft[field.key].from">
            <span aria-hidden="true">–</span>
            <input :id="'filter-' + field.key + '-to'" :name="'filter.' + field.key + '.to'"
                   :type="field.kind === 'date_range' ? 'date' : 'text'"
                   :inputmode="field.kind === 'int_range' ? 'numeric' : field.kind === 'decimal_range' || field.kind === 'number_range' ? 'decimal' : undefined"
                   :placeholder="t('To')" :aria-label="localized(locale.language, field.label, field.labels) + ' — ' + t('To')"
                   v-model="rangeDraft[field.key].to">
          </div>
        </div>
        <div v-else-if="field.kind === 'multiselect' && field.choices" class="flint-field" :data-flint-tooltip="field.tooltip && t(field.tooltip)">
          <label :for="'filter-' + field.key">{{ localized(locale.language, field.label, field.labels) }}</label>
          <ChoicePicker :id="'filter-' + field.key" :label="localized(locale.language, field.label, field.labels)"
                        multiple list-only :choices="field.choices" :model-value="multiDraft[field.key] ?? []"
                        @update:model-value="multiDraft[field.key] = Array.isArray($event) ? $event : []" />
          <input type="hidden" :name="'filter.' + field.key" :value="(multiDraft[field.key] ?? []).join(',')">
        </div>
        <div v-else class="flint-field" :data-flint-tooltip="field.tooltip && t(field.tooltip)">
          <label :for="'filter-' + field.key">{{ localized(locale.language, field.label, field.labels) }}</label>
          <select v-if="field.choices" :id="'filter-' + field.key" :name="'filter.' + field.key"
                  v-model="filterDraft[field.key]">
            <option value="">{{ t(field.key === 'deleted' ? 'Active' : 'Any') }}</option>
            <option v-for="choice in field.choices" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
          </select>
          <input v-else :id="'filter-' + field.key" :name="'filter.' + field.key"
                 :type="field.kind === 'date' ? 'date' : 'text'" v-model="filterDraft[field.key]"
                 :inputmode="field.kind === 'integer' ? 'numeric' : field.kind === 'decimal' || field.kind === 'float' ? 'decimal' : undefined">
        </div>
      </template>
    </div>
    <div class="flint-filter-actions">
      <button class="flint-button flint-button-secondary" type="submit" :disabled="busy">{{ t('Apply filters') }}</button>
      <button v-if="count" class="flint-button flint-button-secondary" type="button" :disabled="busy"
              @click="emit('reset')">{{ t('Reset filters') }}</button>
    </div>
  </form>
</template>
