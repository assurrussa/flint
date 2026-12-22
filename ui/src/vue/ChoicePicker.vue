<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, watch } from 'vue'
import type { FieldChoice } from '../shared/contracts.ts'
import type { ChoicePickerProps, ChoiceValue } from '../shared/choiceSearch.ts'
import { createChoicePicker, initialChoicePicker, pickerView, revealChoice } from '../shared/choiceSearch.ts'
import { useLocale } from './locale.ts'

const props = defineProps<ChoicePickerProps & { modelValue?: ChoiceValue }>()
const emit = defineEmits<{ 'update:modelValue': [value: ChoiceValue] }>()
const { locale, t } = useLocale()
const input = shallowRef<HTMLInputElement>()
const state = shallowRef(initialChoicePicker())
const picker = createChoicePicker(next => { state.value = next })
onBeforeUnmount(() => picker.dispose())
watch([() => props.source, () => props.disabled || props.searchDisabled], (_next, _old, cleanup) => {
  picker.close()
  cleanup(() => picker.cancel())
}, { immediate: true })
watch([() => props.modelValue, () => props.choices, () => props.resolve, () => props.source], (_next, _old, cleanup) => {
  const abort = picker.sync(props.modelValue, props.choices, props.resolve, props.source)
  if (abort) cleanup(abort)
}, { immediate: true, deep: true })
const view = computed(() => pickerView(state.value, props, props.modelValue, locale.value.language))
const listID = computed(() => props.id + '-choices')
watch(() => view.value.active, index => revealChoice(listID.value, index), { flush: 'post' })

function pick(choice: FieldChoice) {
  if (state.value.creating || view.value.inputDisabled) return
  if (!choice.value && props.tagCreate) {
    void picker.create(props.tagCreate, state.value.query?.trim() ?? '', select)
  } else select(choice)
}

function select(choice: FieldChoice) {
  picker.select(choice)
  emit('update:modelValue', view.value.add(choice))
}

function remove(id: string) {
  emit('update:modelValue', view.value.remove(id))
  input.value?.focus()
}

function keys(event: KeyboardEvent) {
  if (event.isComposing) return
  if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    event.preventDefault()
    picker.open()
    picker.move(event.key === 'ArrowDown' ? 1 : -1, view.value.options.length)
  } else if (view.value.open && event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    picker.close()
  } else if ((view.value.open || props.multiple) && event.key === 'Enter') {
    event.preventDefault()
    if (!view.value.open) { picker.open(); return }
    picker.enter(() => {
      const choice = view.value.options[view.value.active]
      if (choice) pick(choice)
    })
  }
}
</script>

<template>
  <div class="flint-choice-picker">
    <div v-if="view.selection.length" class="flint-choice-selection">
      <button v-for="item in view.selection" :key="item.value" type="button" :disabled="disabled || state.creating"
              :aria-label="t('Remove {name}', { name: item.label })" @click="remove(item.value)">
        {{ item.label }}<span aria-hidden="true">×</span>
      </button>
      <button type="button" class="flint-choice-clear" :disabled="disabled || state.creating"
              @click="emit('update:modelValue', []); input?.focus()">{{ t('Clear all') }}</button>
    </div>
    <div v-if="view.hint" :id="id + '-minimum'" class="flint-field-hint">{{ view.hint }}</div>
    <div v-if="state.lookupFailed" class="flint-field-error" role="alert">{{ t('Could not load selected options.') }}</div>
    <div v-if="state.createFailed" class="flint-field-error" role="alert">{{ t('Could not create the option.') }}</div>
    <input ref="input" :id="id" role="combobox" type="text" maxlength="100" autocomplete="off"
           :aria-label="label" :aria-autocomplete="listOnly ? 'none' : 'list'" :aria-controls="listID" :aria-expanded="view.open"
           :aria-busy="state.creating" :readonly="listOnly || state.creating"
           :aria-activedescendant="view.open && view.options[view.active] ? listID + '-' + view.active : undefined"
           :aria-required="required || !!minItems" :aria-invalid="!!errorId" :disabled="view.inputDisabled"
           :aria-describedby="[errorId, view.hint && id + '-minimum'].filter(Boolean).join(' ') || undefined"
           :value="view.open ? state.query : view.label" :placeholder="(view.open ? view.label : '') || placeholder || t(listOnly ? 'Select options' : 'Search options')"
           @focus="picker.open()" @click="picker.open()" @blur="picker.close()"
           @input="picker.search(source, ($event.target as HTMLInputElement).value)" @keydown="keys">
    <div class="flint-choice-popup" :hidden="!view.open">
      <ul :id="listID" role="listbox" :aria-label="label || t('Search options')">
        <li v-for="(choice, index) in view.options" :id="listID + '-' + index" :key="choice.value" role="option"
            :aria-selected="choice.value === (modelValue ?? '')" :data-active="index === view.active"
            @mousedown.prevent @click="pick(choice)">{{ choice.label }}</li>
      </ul>
      <p v-if="view.notice" role="status">{{ view.notice }}</p>
    </div>
  </div>
</template>
