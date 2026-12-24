<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { requiredColumn, type RepeatTable } from '../shared/repeater.ts'
import ComputedField from './ComputedField.vue'
import { useLocale } from './locale.ts'
import Icon from './Icon.vue'
import '../shared/repeater.css'

const interactiveDragTarget = 'input, textarea, select, button, a, [contenteditable="true"], [contenteditable=""]'

const props = defineProps<{ view: RepeatTable, prefix: string }>()
const { t } = useLocale()
const sectionRef = ref<HTMLElement | null>(null)
const group = computed(() => props.view.group)
const id = computed(() => props.prefix + 'group-' + group.value.key)
const canDrag = computed(() => !!props.view.actions && group.value.reorderable && !props.view.busy)
const dragIndex = ref<number | null>(null)
const dropIndex = ref<number | null>(null)
const announcement = ref('')
const announcementSeq = ref(0)

function announce(position: number) {
  announcementSeq.value += 1
  announcement.value = t('Moved item to position {position} of {total}', { position, total: props.view.rows.length })
}

function reorder(from: number, to: number) {
  const actions = props.view.actions
  if (!actions || from === to || to < 0 || to >= props.view.rows.length) return
  actions(group.value, from, 'move', to)
  announce(to + 1)
}

function stepMove(index: number, dir: 'up' | 'down') {
  const actions = props.view.actions
  if (!actions) return
  const target = index + (dir === 'up' ? -1 : 1)
  actions(group.value, index, dir)
  if (target >= 0 && target < props.view.rows.length) {
    announce(target + 1)
    void nextTick(() => {
      const rowsEl = sectionRef.value?.querySelectorAll('tbody tr.flint-repeat-row')
      const rowEl = rowsEl?.[target]
      const preferred = rowEl?.querySelector<HTMLButtonElement>(`button[data-move="${dir}"]:not(:disabled)`)
        ?? rowEl?.querySelector<HTMLButtonElement>('button[data-move]:not(:disabled)')
      preferred?.focus({ preventScroll: true })
    })
  }
}

function onDragStart(index: number, event: DragEvent) {
  if (!canDrag.value || (event.target instanceof Element && event.target.closest(interactiveDragTarget))) {
    event.preventDefault()
    return
  }
  dragIndex.value = index
  if (event.dataTransfer) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', String(index))
  }
}

function onDragOver(index: number, event: DragEvent) {
  if (!canDrag.value || dragIndex.value === null) return
  event.preventDefault()
  if (event.dataTransfer) event.dataTransfer.dropEffect = 'move'
  dropIndex.value = index
}

function onDrop(index: number, event: DragEvent) {
  if (!canDrag.value || dragIndex.value === null) return
  event.preventDefault()
  reorder(dragIndex.value, index)
  dragIndex.value = null
  dropIndex.value = null
}

function onDragEnd() {
  dragIndex.value = null
  dropIndex.value = null
}
</script>

<template>
  <section ref="sectionRef" class="flint-repeater" :aria-labelledby="id">
    <h3 :id="id"><span :data-required="view.actions && group.min > 0 ? '' : undefined">{{ view.label }}</span> <small aria-hidden="true">{{ view.rows.length }}</small></h3>
    <p :key="announcementSeq" role="status" class="flint-sr-only">{{ announcement }}</p>
    <p v-if="view.error" data-field-invalid="" class="flint-field-error">{{ view.error }}</p>
    <table v-if="view.rows.length" :aria-labelledby="id">
      <thead><tr>
        <th v-for="(text, index) in view.headers" :key="index" scope="col"
          :data-required="requiredColumn(view, index) ? '' : undefined">{{ text }}</th>
        <th v-if="view.actions" class="flint-repeat-actions" scope="col">{{ t('Actions') }}</th>
      </tr></thead>
      <tbody>
        <tr v-for="(row, index) in view.rows" :key="row.uid" class="flint-repeat-row"
            :draggable="canDrag"
            :data-dragging="dragIndex === index ? 'true' : undefined"
            :data-drop-target="dropIndex === index && dragIndex !== index ? 'true' : undefined"
            @dragstart="onDragStart(index, $event)"
            @dragover="onDragOver(index, $event)"
            @drop="onDrop(index, $event)"
            @dragend="onDragEnd">
          <td v-for="(cell, i) in row.cells" :key="cell.field.key">
            <template v-if="!cell.field.concealed">
              <slot v-if="cell.text === undefined" :cell="cell" :uid="row.uid" />
              <ComputedField v-else :label="view.headers[i]" :text="cell.text" :error="cell.error"
                             :id="id + '-' + row.uid + '-' + cell.field.key" />
            </template>
          </td>
          <td v-if="view.actions">
            <p v-if="row.error" class="flint-field-error" data-field-invalid="">{{ row.error }}</p>
            <div class="flint-repeat-actions">
              <template v-if="group.reorderable">
                <span class="flint-drag-handle" :data-disabled="!canDrag ? 'true' : undefined" aria-hidden="true" :title="t('Drag to reorder')">⠿</span>
                <button type="button" data-move="up" class="flint-icon-button" :aria-label="t('Move up')" :title="t('Move up')"
                        :disabled="view.busy || !index" @click="stepMove(index, 'up')"><Icon name="chevron" /></button>
                <button type="button" data-move="down" class="flint-icon-button" :aria-label="t('Move down')" :title="t('Move down')"
                        :disabled="view.busy || index === view.rows.length - 1" @click="stepMove(index, 'down')"><Icon name="chevron" /></button>
              </template>
              <button type="button" class="flint-icon-button" :aria-label="t('Remove item')" :title="t('Remove item')"
                      :disabled="view.busy" @click="view.actions(group, index, 'remove')"><Icon name="trash" /></button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
    <button v-if="view.actions" type="button" class="flint-button flint-button-secondary"
            :disabled="view.busy || view.rows.length >= group.max" @click="view.actions(group, 0, 'add')">
      <Icon name="plus" />{{ t('Add item') }}
    </button>
    <p v-else-if="!view.rows.length">{{ t('No records found.') }}</p>
  </section>
</template>
