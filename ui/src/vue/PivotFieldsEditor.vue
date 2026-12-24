<script setup lang="ts">
import { computed } from 'vue'
import type { Field, FieldChoice, FieldValue } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{
  id: string
  fieldKey: string
  pivotFields: Field[]
  selectedIds: string[]
  choices?: readonly FieldChoice[]
  pivotChoices?: Record<string, FieldChoice[]>
  values?: Record<string, Record<string, FieldValue>>
  errors?: Record<string, string>
  disabled?: boolean
}>()

const emit = defineEmits<{
  change: [itemId: string, pivotKey: string, value: FieldValue]
}>()

const { locale, t } = useLocale()
const labelById = computed(() => {
  const map = new Map<string, string>()
  for (const c of props.choices ?? []) map.set(c.value, c.label)
  return map
})

function choicesFor(pf: Field) {
  return props.pivotChoices?.[`${props.fieldKey}.${pf.key}`] ?? props.pivotChoices?.[pf.key]
}
</script>

<template>
  <div v-if="selectedIds.length && pivotFields.length" class="flint-pivot-table" :data-pivot-editor="fieldKey">
    <div v-for="itemId in selectedIds" :key="itemId" class="flint-pivot-row" :data-pivot-item="itemId">
      <div class="flint-pivot-row-title">{{ labelById.get(itemId) ?? `#${itemId}` }}</div>
      <div class="flint-pivot-fields">
        <div
          v-for="pf in pivotFields"
          :key="pf.key"
          class="flint-field"
          :data-field-invalid="errors?.[`${fieldKey}.${itemId}.${pf.key}`] ? '' : undefined"
          :data-required="pf.required ? '' : undefined"
        >
          <label :for="`${id}-pivot-${itemId}-${pf.key}`">{{ localized(locale.language, pf.label, pf.labels) }}</label>
          <input
            v-if="pf.kind === 'boolean'"
            :id="`${id}-pivot-${itemId}-${pf.key}`"
            type="checkbox"
            :checked="values?.[itemId]?.[pf.key] === true"
            :disabled="disabled"
            :aria-invalid="errors?.[`${fieldKey}.${itemId}.${pf.key}`] ? true : undefined"
            :aria-describedby="errors?.[`${fieldKey}.${itemId}.${pf.key}`] ? `${id}-pivot-${itemId}-${pf.key}-error` : undefined"
            @change="emit('change', itemId, pf.key, ($event.currentTarget as HTMLInputElement).checked)"
          >
          <select
            v-else-if="pf.kind === 'select' && choicesFor(pf)"
            :id="`${id}-pivot-${itemId}-${pf.key}`"
            :value="values?.[itemId]?.[pf.key] == null ? '' : String(values[itemId][pf.key])"
            :disabled="disabled"
            :required="pf.required"
            :aria-invalid="!!errors?.[`${fieldKey}.${itemId}.${pf.key}`]"
            :aria-describedby="errors?.[`${fieldKey}.${itemId}.${pf.key}`] ? `${id}-pivot-${itemId}-${pf.key}-error` : undefined"
            @change="emit('change', itemId, pf.key, ($event.currentTarget as HTMLSelectElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLSelectElement).value)"
          >
            <option value="">{{ t('Choose an option') }}</option>
            <option v-for="c in choicesFor(pf)" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
          <input
            v-else-if="pf.kind === 'date'"
            :id="`${id}-pivot-${itemId}-${pf.key}`"
            type="date"
            :value="typeof values?.[itemId]?.[pf.key] === 'string' ? values[itemId][pf.key] : ''"
            :disabled="disabled"
            :required="pf.required"
            :aria-invalid="!!errors?.[`${fieldKey}.${itemId}.${pf.key}`]"
            :aria-describedby="errors?.[`${fieldKey}.${itemId}.${pf.key}`] ? `${id}-pivot-${itemId}-${pf.key}-error` : undefined"
            @input="emit('change', itemId, pf.key, ($event.currentTarget as HTMLInputElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLInputElement).value)"
          >
          <textarea
            v-else-if="pf.kind === 'textarea'"
            :id="`${id}-pivot-${itemId}-${pf.key}`"
            rows="2"
            :value="values?.[itemId]?.[pf.key] == null ? '' : String(values[itemId][pf.key])"
            :disabled="disabled"
            :required="pf.required"
            :aria-invalid="!!errors?.[`${fieldKey}.${itemId}.${pf.key}`]"
            :aria-describedby="errors?.[`${fieldKey}.${itemId}.${pf.key}`] ? `${id}-pivot-${itemId}-${pf.key}-error` : undefined"
            @input="emit('change', itemId, pf.key, ($event.currentTarget as HTMLTextAreaElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLTextAreaElement).value)"
          />
          <input
            v-else
            :id="`${id}-pivot-${itemId}-${pf.key}`"
            type="text"
            :inputmode="pf.kind === 'integer' ? 'numeric' : undefined"
            :value="values?.[itemId]?.[pf.key] == null ? '' : String(values[itemId][pf.key])"
            :disabled="disabled"
            :required="pf.required"
            :aria-invalid="!!errors?.[`${fieldKey}.${itemId}.${pf.key}`]"
            :aria-describedby="errors?.[`${fieldKey}.${itemId}.${pf.key}`] ? `${id}-pivot-${itemId}-${pf.key}-error` : undefined"
            @input="emit('change', itemId, pf.key, ($event.currentTarget as HTMLInputElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLInputElement).value)"
          >
          <p v-if="errors?.[`${fieldKey}.${itemId}.${pf.key}`]" :id="`${id}-pivot-${itemId}-${pf.key}-error`" class="flint-field-error">
            {{ errors[`${fieldKey}.${itemId}.${pf.key}`] }}
          </p>
        </div>
      </div>
    </div>
  </div>
</template>
