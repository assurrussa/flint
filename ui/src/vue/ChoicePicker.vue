<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import type { EditorValue, FieldChoice } from '../shared/contracts.ts'
import type { ChoiceSource } from '../shared/choiceSearch.ts'
import { createChoicePicker, initialChoicePicker, pickerLabel, pickerOptions, revealChoice } from '../shared/choiceSearch.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{
  id: string, url: ChoiceSource, choices: FieldChoice[], value?: EditorValue, required: boolean,
  nullable: boolean, disabled: boolean, errorId?: string
}>()
const emit = defineEmits<{ change: [value: EditorValue] }>()
const { t } = useLocale()
const state = shallowRef(initialChoicePicker())
const picker = createChoicePicker(next => { state.value = next })
watch(() => props.url, (_url, _old, cleanup) => {
  picker.close()
  cleanup(() => picker.cancel())
}, { immediate: true })
const open = computed(() => state.value.query !== undefined && !props.disabled)
const label = computed(() => pickerLabel(state.value, props.choices, props.value))
const options = computed(() => pickerOptions(state.value, props.choices,
  props.nullable && !props.required && props.value != null ? t('No selection') : undefined))
const listID = computed(() => props.id + '-choices')
watch(() => state.value.index, index => revealChoice(listID.value, index), { flush: 'post' })
const notice = computed(() => state.value.status === 'loading' ? t('Searching options…') : state.value.status === 'error'
  ? t('Could not search options.') : !options.value.length ? t('No matching options.') : '')

function pick(choice: FieldChoice) {
  picker.select(choice)
  emit('change', choice.value || null)
}

function keys(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    picker.open()
    picker.move(event.key === 'ArrowDown' ? 1 : -1, options.value.length)
  } else if (open.value && event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    picker.close()
  } else if (open.value && event.key === 'Enter') {
    event.preventDefault()
    const choice = options.value[state.value.index]
    if (choice) pick(choice)
  }
}
</script>

<template>
  <div class="flint-choice-picker">
    <input :id="id" role="combobox" type="text" maxlength="100" autocomplete="off"
           aria-autocomplete="list" :aria-controls="listID" :aria-expanded="open"
           :aria-activedescendant="open && options[state.index] ? listID + '-' + state.index : undefined"
           :aria-required="required" :aria-invalid="!!errorId" :aria-describedby="errorId" :disabled="disabled"
           :value="open ? state.query : label" :placeholder="(open ? label : '') || t('Search options')"
           @focus="picker.open()" @click="picker.open()" @blur="picker.close()"
           @input="picker.search(url, ($event.target as HTMLInputElement).value)" @keydown="keys">
    <div class="flint-choice-popup" :hidden="!open">
      <ul :id="listID" role="listbox" :aria-labelledby="id + '-label'">
        <li v-for="(choice, index) in options" :id="listID + '-' + index" :key="choice.value" role="option"
            :aria-selected="choice.value === (value ?? '')" :data-active="index === state.index"
            @mousedown.prevent @click="pick(choice)">{{ choice.label }}</li>
      </ul>
      <p v-if="notice" role="status">{{ notice }}</p>
    </div>
  </div>
</template>
