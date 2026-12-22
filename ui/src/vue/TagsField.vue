<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Field } from '../shared/contracts.ts'
import { appendTags, normalizeTagList } from '../shared/extraFields.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

const props = defineProps<{
  id: string
  field: Field
  modelValue: unknown
  disabled: boolean
  errorId?: string
  placeholder?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [next: string[]] }>()

const { t } = useLocale()
const draft = ref('')
const tags = computed(() => normalizeTagList(props.modelValue))
const maxItems = computed(() => props.field.tags?.maxItems || props.field.maxItems || 0)
const maxLen = computed(() => props.field.tags?.maxTagLength || 0)
const suggestions = computed(() => (props.field.tags?.suggestions ?? []).filter(s => !tags.value.includes(s)))
const listId = computed(() => suggestions.value.length ? `${props.id}-suggestions` : undefined)
const canAdd = computed(() => !props.disabled && (!maxItems.value || tags.value.length < maxItems.value))

function add(raw: string) {
  const next = appendTags(tags.value, raw, maxItems.value || undefined, maxLen.value || undefined)
  if (next.length !== tags.value.length) emit('update:modelValue', next)
  draft.value = ''
}

function onKeyDown(event: KeyboardEvent) {
  if (event.key === 'Enter' || event.key === ',') {
    event.preventDefault()
    if (draft.value.trim()) add(draft.value)
  } else if (event.key === 'Backspace' && !draft.value && tags.value.length && !props.disabled) {
    emit('update:modelValue', tags.value.slice(0, -1))
  }
}
</script>

<template>
  <div class="flint-tags-editor" :aria-describedby="errorId">
    <div v-if="tags.length > 0" class="flint-tags-chips">
      <span v-for="tag in tags" :key="tag" class="flint-tag-chip">
        <span>{{ tag }}</span>
        <button v-if="!disabled" type="button" :aria-label="`${t('Remove')} ${tag}`"
                @click="emit('update:modelValue', tags.filter(item => item !== tag))">×</button>
      </span>
    </div>
    <div class="flint-tags-input-row">
      <input :id="id" type="text" :list="listId" :disabled="!canAdd"
             :maxlength="maxLen || undefined" :placeholder="placeholder || t('Add tag and press Enter')"
             :value="draft" @keydown="onKeyDown"
             @input="draft = ($event.currentTarget as HTMLInputElement).value">
      <button type="button" class="flint-button flint-button-secondary"
              :disabled="!canAdd || !draft.trim()" @click="add(draft)">
        {{ t('Add') }}
      </button>
    </div>
    <datalist v-if="listId" :id="listId">
      <option v-for="s in suggestions" :key="s" :value="s" />
    </datalist>
  </div>
</template>
