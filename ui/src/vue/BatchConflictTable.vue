<script setup lang="ts">
import { computed } from 'vue'
import type { BatchEditColumn, BatchEditConflict, BatchEditRow, FieldValue } from '../shared/contracts.ts'
import { formatBatchValue, type BatchEditRowMeta } from '../shared/batchEditor.ts'
import { localized } from '../shared/locale.ts'
import Alert from './Alert.vue'
import Button from './Button.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{
  conflicts: readonly BatchEditConflict[]
  columns: readonly BatchEditColumn[]
  colMap: ReadonlyMap<string, BatchEditColumn>
  rowMap: ReadonlyMap<string, BatchEditRowMeta>
  drafts: Record<string, Record<string, FieldValue>>
  baselines: Record<string, BatchEditRow>
  labelFor: (row: BatchEditRowMeta) => string
}>()

const emit = defineEmits<{ resolve: [id: string, strategy: 'keep' | 'accept'] }>()
const { locale, t } = useLocale()

const conflictItems = computed(() => props.conflicts.map(conflict => {
  const meta = props.rowMap.get(conflict.id) ?? { id: conflict.id }
  const draftForRow = props.drafts[conflict.id] ?? {}
  const origRow = props.baselines[conflict.id]
  const changedKeys = Object.keys(draftForRow)
  const keys = changedKeys.length > 0 ? changedKeys : props.columns.map(c => c.key)
  return {
    conflict,
    label: props.labelFor(meta),
    fields: keys.map(key => ({
      key,
      col: props.colMap.get(key)!,
      original: origRow?.values?.[key],
      yours: Object.hasOwn(draftForRow, key) ? draftForRow[key] : origRow?.values?.[key],
      current: conflict.values[key],
    })).filter(item => !!item.col),
  }
}))
</script>

<template>
  <Alert v-if="conflicts.length > 0" tone="warning" :title="t('One or more records changed since they were opened.')">
    <p>{{ t('Resolve conflicts before reviewing changes again.') }}</p>
    <div class="flint-batch-table-wrap">
      <table class="flint-batch-conflict-table" data-batch-conflicts="">
        <thead>
          <tr>
            <th scope="col">{{ t('Row') }}</th>
            <th scope="col">{{ t('Field') }}</th>
            <th scope="col">{{ t('Original') }}</th>
            <th scope="col">{{ t('Your change') }}</th>
            <th scope="col">{{ t('Current') }}</th>
            <th scope="col">{{ t('Actions') }}</th>
          </tr>
        </thead>
        <tbody>
          <template v-for="entry in conflictItems" :key="entry.conflict.id">
            <tr v-for="(field, idx) in entry.fields" :key="entry.conflict.id + ':' + field.key" :data-conflict-row="entry.conflict.id">
              <th v-if="idx === 0" scope="row" :rowspan="entry.fields.length">{{ entry.label }}</th>
              <td>{{ localized(locale.language, field.col.label, field.col.labels) }}</td>
              <td>{{ formatBatchValue(field.col, field.original, locale.language) }}</td>
              <td>{{ formatBatchValue(field.col, field.yours, locale.language) }}</td>
              <td>{{ formatBatchValue(field.col, field.current, locale.language) }}</td>
              <td v-if="idx === 0" :rowspan="entry.fields.length">
                <div class="flint-batch-conflict-actions">
                  <Button variant="primary" :data-conflict-keep="entry.conflict.id" @click="emit('resolve', entry.conflict.id, 'keep')">
                    {{ t('Keep my value') }}
                  </Button>
                  <Button variant="secondary" :data-conflict-accept="entry.conflict.id" @click="emit('resolve', entry.conflict.id, 'accept')">
                    {{ t('Use current value') }}
                  </Button>
                </div>
              </td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
  </Alert>
</template>
