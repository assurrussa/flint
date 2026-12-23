<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from 'vue'

import { prepareExport } from '../shared/list.ts'
import { exportColumnPreview, exportDraft, focusMovedColumn, moveExportColumn, tableExportFields, type ExportControlsProps } from '../shared/listExport.ts'
import { attachFloatingPosition } from '../shared/popoverPosition.ts'
import '../shared/listExport.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<ExportControlsProps>()
const { t } = useLocale()
const id = useId()
const trigger = ref<HTMLButtonElement>()
const menu = ref<HTMLFormElement>()
const dialog = ref<HTMLDialogElement>()
let detachMenu: (() => void) | undefined
function onMenuToggle(event: Event) {
  detachMenu?.()
  detachMenu = (event as ToggleEvent).newState === 'open'
    ? attachFloatingPosition(trigger.value ?? null, menu.value ?? null, 'end')
    : undefined
}
watch(() => Boolean(props.state.ids), selection => {
  if (selection) {
    detachMenu?.()
    detachMenu = undefined
  }
})
onBeforeUnmount(() => {
  detachMenu?.()
})
const draft = ref<ReturnType<typeof exportDraft>>([])
const keys = computed(() => props.list.exportFields ?? [])
const chosen = computed(() => draft.value.filter(item => item.checked).map(item => item.key))
const labels = computed(() => new Map(props.columns.map(column => [column.key, column.label])))
function move(event: Event, index: number, by: number) {
  const button = event.currentTarget as HTMLButtonElement
  draft.value = moveExportColumn(draft.value, index, by)
  void nextTick(() => focusMovedColumn(button))
}
function configure() {
  props.revealTools()
  menu.value?.hidePopover()
  draft.value = exportDraft(keys.value, props.state.fields)
  dialog.value?.showModal()
}
function apply() {
  props.exporter.apply(chosen.value)
  dialog.value?.close()
  if (!props.state.ids) trigger.value?.click()
}
function switchMode() {
  props.revealTools()
  if (props.state.ids) props.exporter.exit()
  else props.exporter.start()
  void nextTick(() => trigger.value?.focus())
}
</script>

<template>
  <div v-if="state.ids" class="flint-list-bulk flint-export-selection" role="group" :aria-label="t('Export selected records')">
    <strong aria-live="polite">{{ t('Selected {count} of {limit}', { count: state.ids.size, limit: list.exportMaxSelected! }) }}</strong>
    <button ref="trigger" type="button" class="flint-button flint-button-secondary" aria-haspopup="dialog"
      :disabled="busy" @click="configure">{{ t('Columns ({count})', { count: (state.fields ?? keys).length }) }}</button>
    <button v-for="format in list.exportFormats" :key="format" type="button" class="flint-button"
      :disabled="busy || !state.ids.size" @click="exporter.download(list, format)">{{ format.toUpperCase() }}</button>
    <template v-if="list.exportQueueUrl">
      <button v-for="format in list.exportFormats" :key="'queue-' + format" type="button" class="flint-button flint-button-secondary"
              :disabled="busy || !state.ids.size" @click="exporter.queue(list, format)">
        <Icon name="queue" />{{ t('Queue {format}', { format: format.toUpperCase() }) }}
      </button>
    </template>
    <button type="button" class="flint-button flint-button-secondary" :disabled="busy || !state.ids.size"
      @click="exporter.clear">{{ t('Clear selection') }}</button>
    <button type="button" class="flint-button flint-button-secondary" @click="switchMode">{{ t('Exit') }}</button>
    <p v-if="!state.ids.size && !state.message">{{ t('Choose records in the table to enable downloads.') }}</p>
    <p v-if="state.message" :role="state.error ? 'alert' : 'status'" :data-error="state.error || undefined">{{ state.message }}</p>
  </div>
  <template v-else>
    <button ref="trigger" type="button" class="flint-button flint-button-secondary" data-list-extra="" :popovertarget="id" :disabled="busy">
      <Icon name="download" />{{ t('Export') }}<Icon name="down" />
    </button>
    <form ref="menu" :id="id" popover="auto" class="flint-list-popover flint-list-export" :aria-label="t('Export')"
          method="post" :action="list.exportUrl" @toggle="onMenuToggle" @submit="prepareExport($event.currentTarget as HTMLFormElement)">
      <input type="hidden" name="_token">
      <input v-if="state.fields" type="hidden" name="fields" :value="JSON.stringify(state.fields)">
      <p>{{ t('All matching records') }}<template v-if="keys.length"> · {{ t('Columns ({count})', { count: (state.fields ?? keys).length }) }}</template></p>
      <p v-if="list.exportQueueUrl" class="flint-export-channel">{{ t('Download now') }}</p>
      <button v-for="format in list.exportFormats" :key="format" type="submit" class="flint-list-action"
              name="format" :value="format" :disabled="busy">{{ format.toUpperCase() }}</button>
      <button v-if="keys.length" type="button" class="flint-list-action" aria-haspopup="dialog"
              :disabled="busy" @click="configure">{{ t('Configure columns') }}</button>
      <button v-if="list.exportMaxSelected && list.exportContext" type="button" class="flint-list-action"
              :disabled="busy" @click="switchMode">{{ t('Select records') }}</button>
      <template v-if="list.exportQueueUrl">
        <p class="flint-export-channel">{{ t('Run in background') }}</p>
        <button v-for="format in list.exportFormats" :key="'queue-' + format" type="button" class="flint-list-action"
                :disabled="busy" @click="menu?.hidePopover(); exporter.queue(list, format)">
          <Icon name="queue" />{{ t('Queue {format}', { format: format.toUpperCase() }) }}
        </button>
      </template>
      <p v-if="state.error" role="alert">{{ state.message }}</p>
    </form>
  </template>
  <dialog ref="dialog" class="flint-grid-dialog flint-export-dialog" :aria-label="t('Export columns')">
    <header>
      <h2>{{ t('Export columns') }}</h2>
      <button type="button" class="flint-list-action" :aria-label="t('Close')" @click="dialog?.close()"><Icon name="close" /></button>
    </header>
    <div class="flint-grid-settings datagrid-settings">
      <div class="flint-export-summary" aria-live="polite" aria-atomic="true">
        <strong>{{ t('Columns in file · {count} of {total}', { count: chosen.length, total: keys.length }) }}</strong>
        <span v-if="chosen.length">{{ exportColumnPreview(chosen, labels) }}</span>
      </div>
      <ol class="datagrid-column-list">
        <li v-for="(item, index) in draft" :key="item.key">
          <label><input type="checkbox" v-model="item.checked">{{ labels.get(item.key) ?? item.key }}</label>
          <div class="datagrid-position">
            <button type="button" :disabled="!index" :aria-label="t('Move {name} up', { name: labels.get(item.key) ?? item.key })"
              @click="move($event, index, -1)">↑</button>
            <button type="button" :disabled="index === draft.length - 1" :aria-label="t('Move {name} down', { name: labels.get(item.key) ?? item.key })"
              @click="move($event, index, 1)">↓</button>
          </div>
        </li>
      </ol>
    </div>
    <p v-if="!chosen.length" role="alert" class="flint-grid-error">{{ t('Select at least one column.') }}</p>
    <footer>
      <button type="button" class="flint-button flint-button-secondary"
        @click="draft = exportDraft(keys, tableExportFields(keys, columns, layout))">{{ t('As in table') }}</button>
      <button type="button" class="flint-button flint-button-secondary" @click="draft = exportDraft(keys)">{{ t('Defaults') }}</button>
      <button type="button" class="flint-button" :disabled="busy || !chosen.length" @click="apply">{{ t('Apply') }}</button>
    </footer>
  </dialog>
</template>
