<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, shallowRef, watch } from 'vue'
import type { FieldValue, FormProps } from '../shared/contracts.ts'
import type { NestedEditor } from '../shared/editor.ts'
import { createRelationTable, maxRelationSelection, relationRows, type RelationTab } from '../shared/relations.ts'
import { localized } from '../shared/locale.ts'
import { resourceSearch } from '../shared/list.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { useLocale } from './locale.ts'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import GridImage from '../datagrid/vue/GridImage.vue'
import '../shared/relations.css'

const props = defineProps<{ tab: RelationTab, active?: boolean, editable?: boolean, refresh: () => void, cancel?: () => void }>()
defineSlots<{ editor?: (slot: { form: FormProps, nested: NestedEditor }) => unknown }>()
const { locale, t } = useLocale()
const table = createRelationTable(props.cancel ? props.tab.candidatesUrl! : props.tab.url, props.refresh)
const state = shallowRef(table.getState())
onScopeDispose(table.subscribe(() => { state.value = table.getState() }))
onMounted(() => { void table.load() })
watch(() => props.active, active => { if (!active) table.deactivate() }, { flush: 'sync' })
const choosing = ref(false)
const filtering = ref(false)
const attachPivot = ref<Record<string, FieldValue>>({})
const editPivotValues = ref<Record<string, FieldValue>>({})
const dialog = shallowRef<HTMLDialogElement>()
const pivotDialog = shallowRef<HTMLDialogElement>()
const attachButton = shallowRef<HTMLButtonElement>()
const pivotTrigger = shallowRef<HTMLButtonElement | null>(null)
function cancelPicker() {
  dialog.value?.querySelector<HTMLButtonElement>('[data-picker-cancel]')?.click()
}
watch(dialog, (element, _, cleanup) => {
  if (element) cleanup(openFormDialog(element, cancelPicker, attachButton.value))
}, { flush: 'post' })
watch(() => state.value.editingPivot, row => {
  if (row) editPivotValues.value = { ...(row.pivot ?? {}) }
})
watch(pivotDialog, (element, _, cleanup) => {
  if (element) cleanup(openFormDialog(element, () => { if (!state.value.writing) table.closePivot() }, pivotTrigger.value ?? undefined))
}, { flush: 'post' })
const page = computed(() => state.value.page)
const fields = computed(() => page.value && relationRows(page.value, locale.value.language, !!props.editable, props.tab, !!props.cancel))
const hasActions = computed(() => !!fields.value?.rows.some(row => row.actions.length > 0))
const search = computed(() => page.value && resourceSearch(page.value.resource))
const attach = computed(() => props.editable && props.tab.candidatesUrl && props.tab.attachUrl)
const newURL = computed(() => props.editable && props.tab.createUrl)
function saved() {
  choosing.value = false
  table.refresh()
}
</script>

<template>
  <p v-if="editable && (newURL || attach || hasActions)" class="flint-relation-note">
    {{ t('Changes here are saved immediately, even if you cancel the main form.') }}
  </p>
  <div class="flint-relation-toolbar">
    <input v-if="search" class="flint-relation-search" type="search" :aria-label="t('Search')" :placeholder="t('Search')"
      :value="state.filters[search.key] ?? ''" @input="table.filter(search.key, ($event.target as HTMLInputElement).value, true)"
      @keydown.enter.prevent="table.apply()" />
    <button v-if="fields?.filters.length" class="flint-button flint-button-secondary" type="button"
      :aria-expanded="filtering" @click="filtering = !filtering">{{ t('Filters') }}</button>
    <button v-if="newURL" class="flint-button" type="button" :disabled="state.busy"
      @click="table.open(newURL)">{{ t('Add record') }}</button>
    <button v-if="attach" class="flint-button" type="button" :disabled="state.busy" ref="attachButton"
      @click="choosing = true">{{ t('Attach') }}</button>
  </div>
  <div v-if="filtering" class="flint-filter-fields flint-relation-filters">
    <label v-for="field in fields?.filters" :key="field.key" class="flint-field">
      {{ localized(locale.language, field.label, field.labels) }}
      <input v-if="field.kind === 'toggle'" type="checkbox" :checked="state.filters[field.key] === 'true'"
        @change="table.filter(field.key, ($event.target as HTMLInputElement).checked ? 'true' : '')" />
      <select v-else-if="field.choices" :value="state.filters[field.key] ?? ''"
        @change="table.filter(field.key, ($event.target as HTMLSelectElement).value)">
        <option value="">{{ t('Any') }}</option>
        <option v-for="choice in field.choices" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
      </select>
      <input v-else :value="state.filters[field.key] ?? ''" @input="table.filter(field.key, ($event.target as HTMLInputElement).value)"
        @keydown.enter.prevent="table.apply()" />
    </label>
    <div class="flint-actions">
      <button type="button" class="flint-button" :disabled="state.busy" @click="table.apply()">{{ t('Apply filters') }}</button>
      <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy" @click="table.reset">{{ t('Reset') }}</button>
    </div>
  </div>
  <div v-if="state.error" role="alert" class="flint-alert">
    {{ t(state.error) }} <button type="button" class="flint-button flint-button-secondary" @click="table.load()">{{ t('Reload records') }}</button>
  </div>
  <p v-if="!page && state.busy" role="status">{{ t('Loading records…') }}</p>
  <p v-if="state.selected.length >= maxRelationSelection" class="flint-relation-note" role="status">
    {{ t('Select up to {count} records at a time.', { count: maxRelationSelection }) }}
  </p>
  <!-- The grid reads its action slot on mount. The first created row can add that column. -->
  <DataGrid v-if="fields && page" :key="hasActions ? 'actions' : 'values'" :label="tab.title" :busy="state.busy" :columns="fields.columns" :rows="fields.rows"
    :sort="page.sort" :on-sort="table.apply" :pagination="page" :pager="page.gridPager" :on-navigate="table.load"
    :pagination-label="t('Pagination')" :previous-label="t('Previous')" :next-label="t('Next')" :size-label="t('Rows per page')"
    :actions-label="t('Actions')" :empty-label="t('No records found.')">
    <template v-if="hasActions" #actions="{ row }">
      <div class="datagrid-action-list">
        <button v-for="action in row.actions" :key="action.key" type="button" class="flint-button flint-button-secondary"
          :disabled="state.busy" @click="action.key === 'pivot' && (pivotTrigger = $event.currentTarget as HTMLButtonElement); table.action(row, action.key)">{{ action.label }}</button>
      </div>
    </template>
    <template v-if="cancel" #leadingCell="{ row }">
      <label v-if="row.canAttach" class="flint-checkbox">
        <input type="checkbox" :aria-label="t('Select record {id}', { id: row.id })"
          :disabled="state.busy || (state.selected.length >= maxRelationSelection && !state.selected.includes(row.id))"
          :checked="state.selected.includes(row.id)" @change="table.select(row.id)" />
      </label>
    </template>
    <template #cell="{ row, column }">
      <GridImage v-if="column.image" :value="row.values[column.key]" :display="column.image" :alt="column.label" />
      <a v-else-if="row.downloads[column.key]" :href="row.downloads[column.key]" download>{{ t('Download') }}</a>
      <span v-else-if="row.badges[column.key]" class="flint-record-badge" :data-tone="row.badges[column.key]?.tone">{{ row.badges[column.key]?.label }}</span>
      <template v-else>{{ row.values[column.key] ?? '—' }}</template>
    </template>
  </DataGrid>
  <p v-if="cancel && state.pivotErrors?._form && !state.error" role="alert" class="flint-alert">{{ t(state.pivotErrors._form) }}</p>
  <div v-if="cancel && tab.pivotFields?.length" class="flint-pivot-modal-fields">
    <div v-for="pf in tab.pivotFields" :key="pf.key" class="flint-field" :data-field-invalid="state.pivotErrors?.[pf.key] ? '' : undefined" :data-required="pf.required ? '' : undefined">
      <label :for="`attach-pivot-${tab.key}-${pf.key}`">{{ localized(locale.language, pf.label, pf.labels) }}</label>
      <input v-if="pf.kind === 'boolean'" :id="`attach-pivot-${tab.key}-${pf.key}`" type="checkbox"
        :checked="attachPivot[pf.key] === true" :disabled="state.busy"
        :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
        :aria-describedby="state.pivotErrors?.[pf.key] ? `attach-pivot-${tab.key}-${pf.key}-error` : undefined"
        @change="attachPivot = { ...attachPivot, [pf.key]: ($event.currentTarget as HTMLInputElement).checked }" />
      <select v-else-if="pf.kind === 'select' && tab.pivotChoices?.[pf.key]" :id="`attach-pivot-${tab.key}-${pf.key}`"
        :value="attachPivot[pf.key] == null ? '' : String(attachPivot[pf.key])" :disabled="state.busy"
        :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
        :aria-describedby="state.pivotErrors?.[pf.key] ? `attach-pivot-${tab.key}-${pf.key}-error` : undefined"
        @change="attachPivot = { ...attachPivot, [pf.key]: ($event.currentTarget as HTMLSelectElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLSelectElement).value }">
        <option value="">{{ t('Choose an option') }}</option>
        <option v-for="c in tab.pivotChoices[pf.key]" :key="c.value" :value="c.value">{{ c.label }}</option>
      </select>
      <input v-else-if="pf.kind === 'date'" :id="`attach-pivot-${tab.key}-${pf.key}`" type="date"
        :value="typeof attachPivot[pf.key] === 'string' ? attachPivot[pf.key] : ''" :disabled="state.busy"
        :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
        :aria-describedby="state.pivotErrors?.[pf.key] ? `attach-pivot-${tab.key}-${pf.key}-error` : undefined"
        @input="attachPivot = { ...attachPivot, [pf.key]: ($event.currentTarget as HTMLInputElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLInputElement).value }" />
      <textarea v-else-if="pf.kind === 'textarea'" :id="`attach-pivot-${tab.key}-${pf.key}`" rows="2"
        :value="attachPivot[pf.key] == null ? '' : String(attachPivot[pf.key])" :disabled="state.busy"
        :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
        :aria-describedby="state.pivotErrors?.[pf.key] ? `attach-pivot-${tab.key}-${pf.key}-error` : undefined"
        @input="attachPivot = { ...attachPivot, [pf.key]: ($event.currentTarget as HTMLTextAreaElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLTextAreaElement).value }" />
      <input v-else :id="`attach-pivot-${tab.key}-${pf.key}`" type="text" :inputmode="pf.kind === 'integer' ? 'numeric' : undefined"
        :value="attachPivot[pf.key] == null ? '' : String(attachPivot[pf.key])" :disabled="state.busy"
        :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
        :aria-describedby="state.pivotErrors?.[pf.key] ? `attach-pivot-${tab.key}-${pf.key}-error` : undefined"
        @input="attachPivot = { ...attachPivot, [pf.key]: ($event.currentTarget as HTMLInputElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLInputElement).value }" />
      <p v-if="state.pivotErrors?.[pf.key]" :id="`attach-pivot-${tab.key}-${pf.key}-error`" class="flint-field-error">{{ state.pivotErrors[pf.key] }}</p>
    </div>
  </div>
  <footer v-if="cancel" class="flint-editor-actions flint-actions">
    <button class="flint-button flint-button-secondary" type="button" data-picker-cancel="" :disabled="state.writing" @click="cancel()">{{ t('Cancel') }}</button>
    <button class="flint-button" type="button" :disabled="state.busy || !state.selected.length"
      @click="table.attach(tab.attachUrl!, tab.pivotFields?.length ? attachPivot : undefined)">{{ t('Attach') }}{{ state.selected.length ? ' (' + state.selected.length + ')' : '' }}</button>
  </footer>
  <Teleport v-if="state.editingPivot && state.editingPivot.pivotUrl && tab.pivotFields?.length" to="body">
    <dialog ref="pivotDialog" class="flint-editor-dialog" data-surface="modal" aria-labelledby="flint-pivot-edit-title">
      <div class="flint-edit">
        <header class="flint-heading"><h1 id="flint-pivot-edit-title">{{ t('Edit pivot') }} · #{{ state.editingPivot.id }}</h1></header>
        <form class="flint-panel flint-form" @submit.prevent.stop="table.updatePivot(state.editingPivot.pivotUrl!, editPivotValues)">
          <p v-if="state.error || state.pivotErrors?._form" role="alert" class="flint-alert">{{ t(state.error || state.pivotErrors?._form || '') }}</p>
          <div class="flint-pivot-modal-fields">
            <div v-for="pf in tab.pivotFields" :key="pf.key" class="flint-field" :data-field-invalid="state.pivotErrors?.[pf.key] ? '' : undefined" :data-required="pf.required ? '' : undefined">
              <label :for="`edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}`">{{ localized(locale.language, pf.label, pf.labels) }}</label>
              <input v-if="pf.kind === 'boolean'" :id="`edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}`" type="checkbox"
                :checked="editPivotValues[pf.key] === true" :disabled="state.busy"
                :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
                :aria-describedby="state.pivotErrors?.[pf.key] ? `edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}-error` : undefined"
                @change="editPivotValues = { ...editPivotValues, [pf.key]: ($event.currentTarget as HTMLInputElement).checked }" />
              <select v-else-if="pf.kind === 'select' && tab.pivotChoices?.[pf.key]" :id="`edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}`"
                :value="editPivotValues[pf.key] == null ? '' : String(editPivotValues[pf.key])" :disabled="state.busy"
                :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
                :aria-describedby="state.pivotErrors?.[pf.key] ? `edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}-error` : undefined"
                @change="editPivotValues = { ...editPivotValues, [pf.key]: ($event.currentTarget as HTMLSelectElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLSelectElement).value }">
                <option value="">{{ t('Choose an option') }}</option>
                <option v-for="c in tab.pivotChoices[pf.key]" :key="c.value" :value="c.value">{{ c.label }}</option>
              </select>
              <input v-else-if="pf.kind === 'date'" :id="`edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}`" type="date"
                :value="typeof editPivotValues[pf.key] === 'string' ? editPivotValues[pf.key] : ''" :disabled="state.busy"
                :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
                :aria-describedby="state.pivotErrors?.[pf.key] ? `edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}-error` : undefined"
                @input="editPivotValues = { ...editPivotValues, [pf.key]: ($event.currentTarget as HTMLInputElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLInputElement).value }" />
              <textarea v-else-if="pf.kind === 'textarea'" :id="`edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}`" rows="2"
                :value="editPivotValues[pf.key] == null ? '' : String(editPivotValues[pf.key])" :disabled="state.busy"
                :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
                :aria-describedby="state.pivotErrors?.[pf.key] ? `edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}-error` : undefined"
                @input="editPivotValues = { ...editPivotValues, [pf.key]: ($event.currentTarget as HTMLTextAreaElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLTextAreaElement).value }" />
              <input v-else :id="`edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}`" type="text" :inputmode="pf.kind === 'integer' ? 'numeric' : undefined"
                :value="editPivotValues[pf.key] == null ? '' : String(editPivotValues[pf.key])" :disabled="state.busy"
                :required="pf.required" :aria-invalid="state.pivotErrors?.[pf.key] ? true : undefined"
                :aria-describedby="state.pivotErrors?.[pf.key] ? `edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}-error` : undefined"
                @input="editPivotValues = { ...editPivotValues, [pf.key]: ($event.currentTarget as HTMLInputElement).value === '' && pf.nullable ? null : ($event.currentTarget as HTMLInputElement).value }" />
              <p v-if="state.pivotErrors?.[pf.key]" :id="`edit-pivot-${tab.key}-${state.editingPivot.id}-${pf.key}-error`" class="flint-field-error">{{ state.pivotErrors[pf.key] }}</p>
            </div>
          </div>
          <footer class="flint-actions flint-editor-actions">
            <button type="button" class="flint-button flint-button-secondary" :disabled="state.writing" @click="table.closePivot()">{{ t('Cancel') }}</button>
            <button type="submit" class="flint-button" :disabled="state.busy">{{ t('Save') }}</button>
          </footer>
        </form>
      </div>
    </dialog>
  </Teleport>
  <Teleport v-if="choosing" to="body">
    <dialog class="flint-editor-dialog flint-relation-picker" ref="dialog" data-wide="" data-surface="modal"
      aria-labelledby="flint-attach-title">
      <div class="flint-edit">
        <header class="flint-heading"><h1 id="flint-attach-title">{{ t('Attach records') }} · {{ tab.title }}</h1></header>
        <RelationTable :tab="tab" :cancel="() => choosing = false" :refresh="saved" />
      </div>
    </dialog>
  </Teleport>
  <Teleport v-if="state.form && editable" to="body">
    <slot name="editor" :form="state.form" :nested="{ dismiss: table.closeForm, saved: table.refresh }" />
  </Teleport>
</template>
