<script setup lang="ts">
import TableScroll from './TableScroll.vue'
import type { SectionComparison } from '../shared/sectionFields.ts'
import { useLocale } from './locale.ts'

defineProps<{
  rows: SectionComparison[]
  busy?: boolean
  useCurrentLabel?: string
  keepDraftLabel?: string
}>()
const emit = defineEmits<{ resolve: [keepDraft: boolean] }>()
const { t } = useLocale()
</script>

<template>
  <section role="alert" class="flint-conflict">
    <h2>{{ t('Section changed') }}</h2>
    <TableScroll v-if="rows.length">
      <table class="flint-table">
        <thead><tr>
          <th scope="col">{{ t('Field') }}</th><th scope="col">{{ t('Current value') }}</th><th scope="col">{{ t('Your change') }}</th>
        </tr></thead>
        <tbody>
          <tr v-for="row in rows" :key="row.key">
            <th scope="row">{{ row.label }}</th><td>{{ row.current }}</td><td>{{ row.mine }}</td>
          </tr>
        </tbody>
      </table>
    </TableScroll>
    <div class="flint-actions">
      <button type="button" class="flint-button flint-button-secondary" :disabled="busy"
              @click="emit('resolve', false)">{{ useCurrentLabel ?? t('Use current values') }}</button>
      <button v-if="!rows.length || rows.some(row => !row.locked)" type="button" class="flint-button" :disabled="busy"
              @click="emit('resolve', true)">{{ keepDraftLabel ?? t('Keep my changes') }}</button>
    </div>
  </section>
</template>
