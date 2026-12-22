<script setup lang="ts">
import { computed } from 'vue'
import type { Field, FieldValue } from '../shared/contracts.ts'
import { createEmptyRepeaterItem, normalizeRepeaterItems, type RepeaterItem } from '../shared/extraFields.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

const props = defineProps<{
  id: string
  field: Field
  modelValue: unknown
  disabled: boolean
  errorId?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [next: RepeaterItem[]] }>()

const { locale, t } = useLocale()
const cfg = computed(() => props.field.jsonRepeater)
const subfields = computed(() => cfg.value?.fields ?? [])
const items = computed(() => normalizeRepeaterItems(props.modelValue))
const maxItems = computed(() => cfg.value?.maxItems || props.field.maxItems || 0)
const minItems = computed(() => cfg.value?.minItems || props.field.minItems || 0)
const canAdd = computed(() => !props.disabled && (!maxItems.value || items.value.length < maxItems.value))

function updateCell(rowIdx: number, key: string, nextVal: FieldValue) {
  emit('update:modelValue', items.value.map((item, idx) => idx === rowIdx ? { ...item, [key]: nextVal } : item))
}

function move(rowIdx: number, delta: -1 | 1) {
  const target = rowIdx + delta
  if (target < 0 || target >= items.value.length) return
  const next = [...items.value]
  const [entry] = next.splice(rowIdx, 1)
  next.splice(target, 0, entry!)
  emit('update:modelValue', next)
}
</script>

<template>
  <div :id="id" class="flint-json-repeater" :aria-describedby="errorId">
    <div v-for="(item, rowIdx) in items" :key="rowIdx" class="flint-json-repeater-card">
      <div class="flint-json-repeater-head">
        <span>#{{ rowIdx + 1 }}</span>
        <div class="flint-json-repeater-actions">
          <template v-if="cfg?.reorderable">
            <button type="button" class="flint-icon-button" :disabled="disabled || rowIdx === 0"
                    :aria-label="t('Move up')" @click="move(rowIdx, -1)">↑</button>
            <button type="button" class="flint-icon-button" :disabled="disabled || rowIdx + 1 === items.length"
                    :aria-label="t('Move down')" @click="move(rowIdx, 1)">↓</button>
          </template>
          <button type="button" class="flint-button flint-button-secondary"
                  :disabled="disabled || (minItems > 0 && items.length <= minItems)"
                  @click="emit('update:modelValue', items.filter((_, idx) => idx !== rowIdx))">
            {{ t('Remove') }}
          </button>
        </div>
      </div>
      <div class="flint-json-repeater-grid">
        <div v-for="sf in subfields" :key="sf.key" class="flint-field">
          <label :for="`${id}-${rowIdx}-${sf.key}`">{{ localized(locale.language, sf.label, sf.labels) }}</label>
          <input v-if="sf.kind === 'boolean'" :id="`${id}-${rowIdx}-${sf.key}`" type="checkbox"
                 :disabled="disabled" :checked="item[sf.key] === true"
                 @change="updateCell(rowIdx, sf.key, ($event.currentTarget as HTMLInputElement).checked)">
          <textarea v-else-if="sf.kind === 'textarea'" :id="`${id}-${rowIdx}-${sf.key}`"
                    :disabled="disabled" :required="sf.required" :value="item[sf.key] == null ? '' : String(item[sf.key])"
                    @input="updateCell(rowIdx, sf.key, ($event.currentTarget as HTMLTextAreaElement).value)" />
          <input v-else :id="`${id}-${rowIdx}-${sf.key}`"
                 :type="sf.kind === 'date' ? 'date' : sf.kind === 'color' ? 'color' : 'text'"
                 :inputmode="sf.kind === 'integer' ? 'numeric' : sf.kind === 'decimal' || sf.kind === 'float' ? 'decimal' : undefined"
                 :disabled="disabled" :required="sf.required" :value="item[sf.key] == null ? '' : String(item[sf.key])"
                 @input="updateCell(rowIdx, sf.key, ($event.currentTarget as HTMLInputElement).value)">
        </div>
      </div>
    </div>
    <div>
      <button type="button" class="flint-button flint-button-secondary" :disabled="!canAdd"
              @click="emit('update:modelValue', [...items, createEmptyRepeaterItem(subfields)])">
        + {{ cfg?.addLabel ? t(cfg.addLabel) : t('Add item') }}
      </button>
    </div>
  </div>
</template>
