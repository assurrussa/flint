<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import {
  BatchEditor,
  PageHeader,
  Panel,
  panelRequest,
  type BatchEditDescriptor,
  type BatchEditRowMeta,
} from '@assurrussa/flint-vue'

interface PriceDeskData {
  rows: BatchEditRowMeta[]
  batchEdit: BatchEditDescriptor | null
  refreshUrl: string
}

const props = defineProps<{ title: string; data: PriceDeskData }>()
const desk = shallowRef<PriceDeskData>(props.data)
const selectedIds = ref<string[]>([])

async function refreshPage() {
  const res = await panelRequest<PriceDeskData>(desk.value.refreshUrl)
  if (!res.response.ok || !res.data) throw new Error('Refresh failed')
  desk.value = res.data
  return res.data.batchEdit
}
</script>

<template>
  <div data-price-desk="">
    <PageHeader :title="title" />
    <Panel>
      <div class="flint-actions" style="margin-bottom: 0.75rem">
        <label v-for="row in desk.rows" :key="row.id" style="display: inline-flex; align-items: center; gap: 0.35rem">
          <input v-model="selectedIds" type="checkbox" :value="row.id">
          {{ row.label ?? '#' + row.id }}
        </label>
      </div>
      <BatchEditor
        :edit="desk.batchEdit"
        :rows="desk.rows"
        :selected-ids="selectedIds"
        :on-refresh="refreshPage"
      />
    </Panel>
  </div>
</template>
