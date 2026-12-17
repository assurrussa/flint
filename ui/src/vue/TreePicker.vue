<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

import type { ChoiceValue } from '../shared/choiceSearch.ts'
import type { FieldChoice } from '../shared/contracts.ts'
import {
  buildVisibleTreeRows, createTreePicker, selectedTreeIds,
  type TreeSource, type VisibleTreeRow,
} from '../shared/treePicker.ts'
import '../shared/treePicker.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = withDefaults(defineProps<{
  id: string
  label: string
  source?: TreeSource
  choices?: FieldChoice[]
  modelValue?: ChoiceValue
  multiple?: boolean
  leafOnly?: boolean
  minItems?: number
  maxItems?: number
  required?: boolean
  nullable?: boolean
  disabled?: boolean
  errorId?: string
}>(), {
  multiple: false,
  leafOnly: false,
})

const emit = defineEmits<{ 'update:modelValue': [value: ChoiceValue] }>()
const { t } = useLocale()
const rootRef = ref<HTMLDivElement | null>(null)
const triggerRef = ref<HTMLButtonElement | null>(null)
const searchRef = ref<HTMLInputElement | null>(null)
const treeRef = ref<HTMLUListElement | null>(null)

const controller = createTreePicker()
const state = ref(controller.getState())
const stopSub = controller.subscribe(() => {
  state.value = controller.getState()
})

watch(() => [props.source, props.choices] as const, ([source, choices]) => {
  controller.configure(source, choices ?? [])
}, { immediate: true })

function onDocumentClick(event: MouseEvent) {
  if (state.value.open && rootRef.value && !rootRef.value.contains(event.target as Node)) {
    controller.close()
  }
}

onMounted(() => document.addEventListener('click', onDocumentClick))
onBeforeUnmount(() => {
  document.removeEventListener('click', onDocumentClick)
  stopSub()
  controller.dispose()
})

const selected = computed(() => selectedTreeIds(props.modelValue, props.multiple))
const rows = computed(() => buildVisibleTreeRows(state.value, selected.value, props.multiple))

function labelFor(itemId: string) {
  return state.value.labels[itemId] ?? props.choices?.find(c => c.value === itemId)?.label ?? itemId
}

function commitSelection(row: VisibleTreeRow) {
  if (props.disabled || !row.node.selectable) return
  const next = controller.selectNode(row.node, props.modelValue, props.multiple, props.maxItems)
  if (next === undefined) return
  emit('update:modelValue', next)
  if (!props.multiple) closePicker()
}

function closePicker() {
  controller.close()
  triggerRef.value?.focus()
}

function focusRow(nodeId: string | undefined) {
  if (!nodeId) return
  controller.setActive(nodeId)
  requestAnimationFrame(() => {
    const el = treeRef.value?.querySelector<HTMLElement>(`[data-tree-id="${CSS.escape(nodeId)}"]`)
    el?.focus()
  })
}

function togglePopover() {
  if (state.value.open) {
    controller.close()
  } else {
    void controller.open()
    requestAnimationFrame(() => searchRef.value?.focus())
  }
}

function onSearchKeyDown(event: KeyboardEvent) {
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closePicker()
  } else if (event.key === 'ArrowDown' && rows.value.length > 0) {
    event.preventDefault()
    focusRow(rows.value[0].node.id)
  }
}

function onTreeKeyDown(event: KeyboardEvent) {
  if (event.isComposing || rows.value.length === 0) return
  const list = rows.value
  const currentIndex = Math.max(0, list.findIndex(r => r.node.id === state.value.activeId))
  const current = list[currentIndex]
  switch (event.key) {
    case 'ArrowDown':
      event.preventDefault()
      focusRow(list[Math.min(list.length - 1, currentIndex + 1)]?.node.id)
      return
    case 'ArrowUp':
      event.preventDefault()
      focusRow(list[Math.max(0, currentIndex - 1)]?.node.id)
      return
    case 'Home':
      event.preventDefault()
      focusRow(list[0]?.node.id)
      return
    case 'End':
      event.preventDefault()
      focusRow(list[list.length - 1]?.node.id)
      return
    case 'ArrowRight':
      if (!current) return
      event.preventDefault()
      if (current.node.hasChildren && !current.expanded) {
        void controller.toggleExpand(current.node.id)
      } else if (current.expanded && list[currentIndex + 1]?.level === current.level + 1) {
        focusRow(list[currentIndex + 1].node.id)
      }
      return
    case 'ArrowLeft':
      if (!current) return
      event.preventDefault()
      if (current.expanded) {
        void controller.toggleExpand(current.node.id)
      } else if (current.node.parentId) {
        focusRow(current.node.parentId)
      }
      return
    case 'Enter':
    case ' ':
      if (!current) return
      event.preventDefault()
      if (current.node.selectable) commitSelection(current)
      else if (current.node.hasChildren) void controller.toggleExpand(current.node.id)
      return
    case 'Escape':
      event.preventDefault()
      event.stopPropagation()
      closePicker()
      return
  }
}

function onRowClick(row: VisibleTreeRow) {
  controller.setActive(row.node.id)
  if (row.node.selectable) commitSelection(row)
  else if (row.node.hasChildren && state.value.term.trim() === '') void controller.toggleExpand(row.node.id)
}
</script>

<template>
  <div ref="rootRef" class="flint-tree-picker" :data-tree-picker="id">
    <div class="flint-tree-picker-control">
      <div class="flint-tree-picker-chips">
        <span v-if="selected.length === 0" class="flint-tree-status">{{ t('No selection') }}</span>
        <span v-for="itemId in selected" :key="itemId" class="flint-tree-picker-chip" :data-tree-chip="itemId">
          <span>{{ labelFor(itemId) }}</span>
          <button
            v-if="!disabled && (multiple || (!required && nullable !== false))"
            type="button"
            class="flint-tree-picker-chip-remove"
            :aria-label="t('Remove {name}', { name: labelFor(itemId) })"
            @click="emit('update:modelValue', controller.removeId(itemId, modelValue, multiple))"
          >
            <Icon name="close" />
          </button>
        </span>
      </div>
      <button
        :id="id"
        ref="triggerRef"
        type="button"
        class="flint-tree-picker-trigger"
        :disabled="disabled || !source"
        :aria-expanded="state.open"
        :aria-controls="id + '-tree'"
        :aria-invalid="errorId ? true : undefined"
        :aria-describedby="errorId"
        @click="togglePopover"
      >
        {{ state.open ? t('Close tree') : t('Browse tree') }}
      </button>
    </div>

    <div v-if="state.open" class="flint-tree-picker-popover" :data-tree-popover="id">
      <input
        ref="searchRef"
        type="search"
        class="flint-tree-picker-search"
        :aria-label="t('Search {label}', { label })"
        :placeholder="t('Search tree')"
        :value="state.term"
        @input="controller.setTerm(($event.target as HTMLInputElement).value)"
        @keydown="onSearchKeyDown"
      >

      <p v-if="state.error" class="flint-field-error" role="alert">{{ t(state.error) }}</p>
      <p v-if="state.loadingRoots || state.searching" class="flint-tree-status" role="status">{{ t('Loading...') }}</p>
      <p v-if="!state.loadingRoots && !state.searching && rows.length === 0 && !state.error" class="flint-tree-status" role="status">
        {{ t('No matching items.') }}
      </p>

      <ul
        v-if="rows.length > 0"
        ref="treeRef"
        :id="id + '-tree'"
        class="flint-tree-list"
        role="tree"
        :aria-label="label"
        :aria-multiselectable="multiple || undefined"
        @keydown="onTreeKeyDown"
      >
        <li
          v-for="(row, index) in rows"
          :key="row.node.id"
          role="treeitem"
          :tabindex="(state.activeId === row.node.id || (!state.activeId && index === 0)) ? 0 : -1"
          :data-tree-id="row.node.id"
          :data-active="(state.activeId === row.node.id || (!state.activeId && index === 0)) ? 'true' : undefined"
          :data-selectable="row.node.selectable ? 'true' : 'false'"
          :data-disabled="!row.node.selectable ? 'true' : undefined"
          :aria-level="row.level"
          :aria-expanded="row.node.hasChildren && state.term.trim() === '' ? row.expanded : undefined"
          :aria-selected="row.node.selectable ? row.selected : undefined"
          :aria-disabled="(!row.node.selectable && !row.node.hasChildren) || undefined"
          class="flint-tree-row"
          :style="{ '--flint-tree-level': row.level }"
          @focus="controller.setActive(row.node.id)"
          @click="onRowClick(row)"
        >
          <button
            v-if="row.node.hasChildren && state.term.trim() === ''"
            type="button"
            tabindex="-1"
            class="flint-tree-toggle"
            :data-tree-toggle="row.node.id"
            :data-expanded="row.expanded ? 'true' : undefined"
            :aria-label="row.expanded ? t('Collapse {name}', { name: row.node.label }) : t('Expand {name}', { name: row.node.label })"
            @click.stop="controller.toggleExpand(row.node.id)"
          >
            <Icon name="chevron" />
          </button>
          <span v-else class="flint-tree-spacer" aria-hidden="true" />

          <span
            v-if="multiple"
            class="flint-tree-check"
            :data-state="row.selected ? 'checked' : row.indeterminate ? 'indeterminate' : 'unchecked'"
            aria-hidden="true"
          >
            {{ row.selected ? '✓' : row.indeterminate ? '−' : '' }}
          </span>

          <span class="flint-tree-label">
            <span>{{ row.node.label }}</span>
            <span v-if="row.node.path && row.node.path.length > 0" class="flint-tree-path">{{ row.node.path.join(' / ') }}</span>
          </span>

          <span v-if="row.loading" class="flint-tree-status">…</span>
          <span v-if="!row.node.selectable && row.node.disabledReason" class="flint-tree-status">{{ row.node.disabledReason }}</span>
          <span v-else-if="leafOnly && row.node.hasChildren && !row.node.selectable" class="flint-tree-status">{{ t('Branch') }}</span>
        </li>
      </ul>

      <p v-if="state.truncated" class="flint-tree-status">{{ t('More items exist. Narrow your search to see others.') }}</p>
    </div>
  </div>
</template>
