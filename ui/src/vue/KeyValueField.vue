<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { Field } from '../shared/contracts.ts'
import { objectToPairs, pairsToObject, type KeyValuePair } from '../shared/extraFields.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

const props = defineProps<{
  id: string
  field: Field
  modelValue: unknown
  disabled: boolean
  errorId?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [next: Record<string, string>] }>()

const { t } = useLocale()
const cfg = computed(() => props.field.keyValue)
const rows = ref<KeyValuePair[]>(objectToPairs(props.modelValue))

watch(() => props.modelValue, incoming => {
  const next = objectToPairs(incoming)
  if (JSON.stringify(pairsToObject(rows.value)) !== JSON.stringify(pairsToObject(next))) {
    rows.value = next
  }
})

const canAdd = computed(() => !props.disabled && (!cfg.value?.maxPairs || rows.value.length < cfg.value.maxPairs))

function commit(next: KeyValuePair[]) {
  rows.value = next
  emit('update:modelValue', pairsToObject(next))
}
</script>

<template>
  <div :id="id" class="flint-kv-editor" :aria-describedby="errorId">
    <div v-if="rows.length > 0" class="flint-kv-header">
      <span>{{ cfg?.keyLabel ? t(cfg.keyLabel) : t('Key') }}</span>
      <span>{{ cfg?.valueLabel ? t(cfg.valueLabel) : t('Value') }}</span>
      <span />
    </div>
    <div v-for="(row, idx) in rows" :key="idx" class="flint-kv-row">
      <input type="text" :disabled="disabled" :value="row.key"
             :maxlength="cfg?.maxKeyLength || undefined"
             :placeholder="cfg?.keyPlaceholder ? t(cfg.keyPlaceholder) : t('Key')"
             :aria-label="`${cfg?.keyLabel || t('Key')} ${idx + 1}`"
             @input="commit(rows.map((r, i) => i === idx ? { ...r, key: ($event.currentTarget as HTMLInputElement).value } : r))">
      <input type="text" :disabled="disabled" :value="row.value"
             :maxlength="cfg?.maxValueLength || undefined"
             :placeholder="cfg?.valuePlaceholder ? t(cfg.valuePlaceholder) : t('Value')"
             :aria-label="`${cfg?.valueLabel || t('Value')} ${idx + 1}`"
             @input="commit(rows.map((r, i) => i === idx ? { ...r, value: ($event.currentTarget as HTMLInputElement).value } : r))">
      <button type="button" class="flint-button flint-button-secondary" :disabled="disabled"
              :aria-label="t('Remove')" @click="commit(rows.filter((_, i) => i !== idx))">×</button>
    </div>
    <div>
      <button type="button" class="flint-button flint-button-secondary" :disabled="!canAdd"
              @click="rows = [...rows, { key: '', value: '' }]">
        + {{ t('Add pair') }}
      </button>
    </div>
  </div>
</template>
