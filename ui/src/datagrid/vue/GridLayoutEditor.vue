<script setup lang="ts">
import { computed } from 'vue'
import type { GridDensity, GridPin } from '../contract.ts'
import { densityOptions, layoutEditor, maxWidth, minWidth, pinOptions, type GridLayoutEditorProps } from '../layout.ts'
import '../grid.css'

const props = defineProps<GridLayoutEditorProps>()
const editor = computed(() => layoutEditor(props))
function t(message: string) { return editor.value.t(message) }
let source = ''
function drag(event: DragEvent, key: string, label: string) {
  source = key
  event.dataTransfer?.setData('text/plain', label)
}
</script>

<template>
  <div class="datagrid-settings">
    <div class="datagrid-setting">
      <label>{{ t('Density') }}
        <select :value="layout.density ?? ''" @change="editor.update({ density: ($event.target as HTMLSelectElement).value as GridDensity || undefined })">
          <option v-for="[value, label] in densityOptions" :key="value" :value="value">{{ t(label) }}</option>
        </select>
      </label>
      <label><input type="checkbox" :checked="!!layout.stickyHeader"
        @change="editor.update({ stickyHeader: ($event.target as HTMLInputElement).checked })" />{{ t('Sticky header') }}</label>
    </div>
    <h3>{{ t('Columns') }}</h3>
    <ol class="datagrid-column-list">
      <li v-for="{ key, label, hidden, lastVisible, pin, width, index } in editor.rows" :key="key"
          @dragover="source && $event.preventDefault()" @drop.prevent="editor.move(source, index); source = ''">
        <span class="datagrid-grip" aria-hidden="true" draggable="true" @dragend="source = ''"
          @dragstart="drag($event, key, label)">⠿</span>
        <label><input type="checkbox" :disabled="lastVisible" :checked="!hidden"
          @change="editor.column(key, { hidden: !($event.target as HTMLInputElement).checked })" />{{ label }}</label>
        <div class="datagrid-position">
          <button type="button" :disabled="!index" :aria-label="t('Move up') + ' · ' + label"
            @click="editor.move(key, index - 1)">↑</button>
          <button type="button" :disabled="index === editor.rows.length - 1" :aria-label="t('Move down') + ' · ' + label"
            @click="editor.move(key, index + 1)">↓</button>
        </div>
        <div class="datagrid-measure">
          <span aria-hidden="true">{{ t('Width, px') }}</span>
          <span aria-hidden="true">{{ t('Pinning') }}</span>
          <input type="number" :key="width ?? 'auto'" :aria-label="t('Width in pixels') + ' · ' + label"
            :placeholder="t('Auto')" :min="minWidth" :max="maxWidth" :value="width"
            @keydown.enter="($event.target as HTMLInputElement).blur()"
            @blur="editor.resize(key, $event.target as HTMLInputElement)" />
          <select :aria-label="t('Pin column') + ' · ' + label" :value="pin ?? ''"
            @change="editor.column(key, { pin: ($event.target as HTMLSelectElement).value as GridPin || undefined })">
            <option v-for="[value, title] in pinOptions" :key="value" :value="value">{{ t(title) }}</option>
          </select>
        </div>
      </li>
    </ol>
  </div>
</template>
