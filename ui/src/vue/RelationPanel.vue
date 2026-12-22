<script setup lang="ts">
import { defineAsyncComponent, ref, watch } from 'vue'
import type { RelationTab } from '../shared/relations.ts'
import FormEditor from './FormEditor.vue'

const RelationTable = defineAsyncComponent(() => import('./RelationTable.vue'))
const props = defineProps<{ tab: RelationTab, active: boolean, editable?: boolean, refresh: () => void }>()
const visited = ref(props.active)
watch(() => props.active, active => { if (active) visited.value = true })
</script>

<template>
  <div class="flint-relation" role="tabpanel" :id="'related-panel-' + tab.key" :aria-labelledby="'related-tab-' + tab.key" :hidden="!active">
    <RelationTable v-if="visited" :tab="tab" :active="active" :editable="editable" :refresh="refresh">
      <template #editor="{ form, nested }"><FormEditor v-bind="form" :nested="nested" /></template>
    </RelationTable>
  </div>
</template>
