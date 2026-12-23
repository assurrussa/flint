<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import type { Field, FieldValue } from '../shared/contracts.ts'
import {
  coerceRepeaterSubfieldValue, createEmptyRepeaterItem, isValidHexColor, normalizeRepeaterItems, type RepeaterItem,
} from '../shared/extraFields.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

const interactiveDragTarget = 'input, textarea, select, button, a, [contenteditable="true"], [contenteditable=""]'

const props = defineProps<{
  id: string
  field: Field
  modelValue: unknown
  disabled: boolean
  errorId?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [next: RepeaterItem[]] }>()

const { locale, t } = useLocale()
const rootRef = ref<HTMLDivElement | null>(null)
const cfg = computed(() => props.field.jsonRepeater)
const subfields = computed(() => cfg.value?.fields ?? [])
const items = computed(() => normalizeRepeaterItems(props.modelValue))
const maxItems = computed(() => cfg.value?.maxItems || props.field.maxItems || 0)
const minItems = computed(() => cfg.value?.minItems || props.field.minItems || 0)
const canAdd = computed(() => !props.disabled && (!maxItems.value || items.value.length < maxItems.value))
const canDrag = computed(() => !!cfg.value?.reorderable && !props.disabled)
const dragIndex = ref<number | null>(null)
const dropIndex = ref<number | null>(null)
const announcement = ref('')
const announcementSeq = ref(0)

function updateCell(rowIdx: number, key: string, nextVal: FieldValue) {
  emit('update:modelValue', items.value.map((item, idx) => idx === rowIdx ? { ...item, [key]: nextVal } : item))
}

function inputValue(sf: Field, cellVal: FieldValue | undefined) {
  if (sf.kind === 'color') return typeof cellVal === 'string' && isValidHexColor(cellVal) ? cellVal : '#000000'
  return cellVal == null ? '' : String(cellVal)
}

function moveTo(from: number, to: number, focusDir?: 'up' | 'down') {
  if (to < 0 || to >= items.value.length || from === to) return
  const next = [...items.value]
  const [entry] = next.splice(from, 1)
  next.splice(to, 0, entry!)
  emit('update:modelValue', next)
  announcementSeq.value += 1
  announcement.value = t('Moved item to position {position} of {total}', { position: to + 1, total: items.value.length })
  if (focusDir) {
    void nextTick(() => {
      const cards = rootRef.value?.querySelectorAll('.flint-json-repeater-card')
      const card = cards?.[to]
      const btn = card?.querySelector<HTMLButtonElement>(`button[data-move="${focusDir}"]:not(:disabled)`)
        ?? card?.querySelector<HTMLButtonElement>('button[data-move]:not(:disabled)')
      btn?.focus({ preventScroll: true })
    })
  }
}

function move(rowIdx: number, delta: -1 | 1) {
  moveTo(rowIdx, rowIdx + delta, delta < 0 ? 'up' : 'down')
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
  moveTo(dragIndex.value, index)
  dragIndex.value = null
  dropIndex.value = null
}

function onDragEnd() {
  dragIndex.value = null
  dropIndex.value = null
}
</script>

<template>
  <div ref="rootRef" :id="id" class="flint-json-repeater" :aria-describedby="errorId">
    <p :key="announcementSeq" role="status" class="flint-sr-only">{{ announcement }}</p>
    <div v-for="(item, rowIdx) in items" :key="rowIdx" class="flint-json-repeater-card"
         :draggable="canDrag"
         :data-dragging="dragIndex === rowIdx ? 'true' : undefined"
         :data-drop-target="dropIndex === rowIdx && dragIndex !== rowIdx ? 'true' : undefined"
         @dragstart="onDragStart(rowIdx, $event)"
         @dragover="onDragOver(rowIdx, $event)"
         @drop="onDrop(rowIdx, $event)"
         @dragend="onDragEnd">
      <div class="flint-json-repeater-head">
        <span class="flint-json-repeater-title">
          <span v-if="cfg?.reorderable" class="flint-drag-handle" :data-disabled="!canDrag ? 'true' : undefined" aria-hidden="true" :title="t('Drag to reorder')">⠿</span>
          <span>#{{ rowIdx + 1 }}</span>
        </span>
        <div class="flint-json-repeater-actions">
          <template v-if="cfg?.reorderable">
            <button type="button" data-move="up" class="flint-icon-button" :disabled="disabled || rowIdx === 0"
                    :aria-label="t('Move up')" @click="move(rowIdx, -1)">↑</button>
            <button type="button" data-move="down" class="flint-icon-button" :disabled="disabled || rowIdx + 1 === items.length"
                    :aria-label="t('Move down')" @click="move(rowIdx, 1)">↓</button>
          </template>
          <button type="button" class="flint-button flint-button-secondary"
                  :disabled="disabled || (minItems > 0 && items.length <= minItems)"
                  @click="emit('update:modelValue', items.filter((_, idx) => idx !== rowIdx))">
            {{ t('Remove') }}
          </button>
        </div>
      </div>
      <div class="flint-json-repeater-grid">
        <div v-for="sf in subfields" :key="sf.key" class="flint-field">
          <label :for="`${id}-${rowIdx}-${sf.key}`">{{ localized(locale.language, sf.label, sf.labels) }}</label>
          <input v-if="sf.kind === 'boolean'" :id="`${id}-${rowIdx}-${sf.key}`" type="checkbox"
                 :disabled="disabled" :checked="item[sf.key] === true"
                 @change="updateCell(rowIdx, sf.key, ($event.currentTarget as HTMLInputElement).checked)">
          <select v-else-if="sf.kind === 'select' && cfg?.choices?.[sf.key]" :id="`${id}-${rowIdx}-${sf.key}`"
                  :disabled="disabled" :required="sf.required" :value="item[sf.key] == null ? '' : String(item[sf.key])"
                  @change="updateCell(rowIdx, sf.key, ($event.currentTarget as HTMLSelectElement).value)">
            <option value="">{{ t('Choose an option') }}</option>
            <option v-for="c in cfg.choices[sf.key]" :key="c.value" :value="c.value">{{ c.label }}</option>
          </select>
          <textarea v-else-if="sf.kind === 'textarea'" :id="`${id}-${rowIdx}-${sf.key}`"
                    :disabled="disabled" :required="sf.required" :value="item[sf.key] == null ? '' : String(item[sf.key])"
                    @input="updateCell(rowIdx, sf.key, ($event.currentTarget as HTMLTextAreaElement).value)" />
          <input v-else :id="`${id}-${rowIdx}-${sf.key}`"
                 :type="sf.kind === 'date' ? 'date' : sf.kind === 'color' ? 'color' : 'text'"
                 :inputmode="sf.kind === 'integer' ? 'numeric' : sf.kind === 'decimal' || sf.kind === 'float' ? 'decimal' : undefined"
                 :disabled="disabled" :required="sf.required" :value="inputValue(sf, item[sf.key])"
                 @input="updateCell(rowIdx, sf.key, coerceRepeaterSubfieldValue(sf.kind, ($event.currentTarget as HTMLInputElement).value))"
                 @blur="(sf.kind === 'integer' || sf.kind === 'float') && updateCell(rowIdx, sf.key, coerceRepeaterSubfieldValue(sf.kind, ($event.currentTarget as HTMLInputElement).value, true))">
        </div>
      </div>
    </div>
    <div>
      <button type="button" class="flint-button flint-button-secondary" :disabled="!canAdd"
              @click="emit('update:modelValue', [...items, createEmptyRepeaterItem(subfields)])">
        + {{ cfg?.addLabel ? t(cfg.addLabel) : t('Add item') }}
      </button>
    </div>
  </div>
</template>
