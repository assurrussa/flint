<script setup lang="ts">
import { ref, shallowRef } from 'vue'
import {
  BatchEditor,
  Checkbox,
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
        <Checkbox v-for="row in desk.rows" :key="row.id" :model-value="selectedIds.includes(row.id)"
          @update:model-value="selectedIds = $event ? [...selectedIds, row.id] : selectedIds.filter(id => id !== row.id)">
          {{ row.label ?? '#' + row.id }}
        </Checkbox>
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
