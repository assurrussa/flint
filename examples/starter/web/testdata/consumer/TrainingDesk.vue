<script setup lang="ts">
import { ref } from 'vue'
import { Link } from '@inertiajs/vue3'
import {
  Button, PageHeader, Panel, SectionEditor, notify, panelRequest, readGridWorkspace, saveGridWorkspace,
  useCommandEditor, useDraftGuard, type PageProps, type SectionDescriptor, type SectionForm,
} from '@assurrussa/flint-vue'
import { DataGrid, type GridLayout } from '@assurrussa/flint-vue/datagrid'
import { columns, publication, sections, updateSession, type TrainingData } from './trainingSchedule'

const props = defineProps<PageProps<TrainingData<SectionForm>>>()
const { target, gridKey } = props.data
const source = { workspace: props.workspace }
const layout = ref<GridLayout>(readGridWorkspace(source, gridKey)?.layout ?? {})
const rows = ref(props.data.rows)
const { state, preview, confirm, reset } = useCommandEditor({}, publication(panelRequest, target))
useDraftGuard(() => state.value.busy || state.value.dirty)

function syncRow(section: SectionDescriptor) {
  if (target) rows.value = updateSession(rows.value, target.id, section.values)
}

async function saveLayout() {
  try {
    await saveGridWorkspace(source, gridKey, { ...readGridWorkspace(source, gridKey), layout: layout.value })
    notify({ type: 'success', message: 'Schedule layout saved.' })
  } catch (error) {
    notify({ type: 'error', message: String(error) })
  }
}
</script>

<template>
  <PageHeader :title="page.title" />
  <Panel>
    <DataGrid label="Schedule" empty-label="No sessions" :columns="columns" :layout="layout" :on-layout-change="value => layout = value"
      :rows="target && state.applied ? updateSession(rows, target.id, { status: 'Published' }) : rows">
      <template #actions="{ row }"><Link :href="row.href">Edit</Link></template>
    </DataGrid>
    <Button variant="secondary" @click="saveLayout">Save schedule layout</Button>
  </Panel>
  <template v-if="target">
    <SectionEditor v-for="{ key, save } in sections" :key="key" :section="target.sections[key]"
      :save-label="save" @saved="syncRow" @rebased="syncRow" />
    <Panel>
      <h2>Publication</h2>
      <p v-if="state.message" role="alert">{{ state.message }}</p>
      <p v-if="state.applied" role="status">Session published.</p>
      <template v-else-if="state.confirmation">
        <p>{{ state.confirmation.summary }}</p>
        <div class="flint-actions">
          <Button @click="confirm()">Confirm publication</Button>
          <Button variant="secondary" @click="reset()">Cancel</Button>
        </div>
      </template>
      <Button v-else :loading="state.busy" :disabled="!state.canPreview" @click="preview()">Preview publication</Button>
    </Panel>
  </template>
</template>
