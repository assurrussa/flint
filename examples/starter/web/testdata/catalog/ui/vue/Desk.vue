<script setup lang="ts">
import { ref } from 'vue'
import { PageHeader, Panel, SectionEditor, type PageProps, type SectionDescriptor, type SectionForm } from '@assurrussa/flint-vue'
import { DataGrid } from '@assurrussa/flint-vue/datagrid'
import { columns, updateRows, type Desk } from '../desk'

const props = defineProps<PageProps<Desk<SectionForm>>>()
const rows = ref(props.data.rows)
const sections = props.data.sections

function syncRow(section: SectionDescriptor) {
  if (sections) rows.value = updateRows(rows.value, sections.general.targetKey, section.values)
}
</script>

<template>
  <PageHeader :title="page.title" />
  <div class="catalog-desk">
    <Panel><DataGrid label="Catalog" :columns="columns" :rows="rows" empty-label="No products" /></Panel>
    <template v-if="sections">
      <SectionEditor :section="sections.general" save-label="Save details"
        @saved="syncRow" @rebased="syncRow" />
      <SectionEditor :section="sections.pricing" save-label="Save price" />
    </template>
  </div>
</template>
