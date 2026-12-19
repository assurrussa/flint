<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { computed, nextTick, ref, watch } from 'vue'
import { inlineDraft, inlineEnabled, inlineInput, sameInlineCell, saveInline, type InlineDraft, type InlineProps } from '../shared/inlineEdit.ts'
import { useDraftGuard } from './composables.ts'
import { useLocale } from './locale.ts'
import Icon from './Icon.vue'

const props = defineProps<InlineProps & { trackEditor: () => () => void }>()
const { t } = useLocale()
const input = computed(() => inlineInput(props))
const title = computed(() => t('Edit {name} in table', { name: input.value.label }))
const trigger = ref<HTMLButtonElement>()
const control = ref<HTMLInputElement | HTMLSelectElement>()
const draft = ref<InlineDraft>()
const error = ref('')
const busy = ref(false)
const active = computed(() => !!draft.value && inlineEnabled(props) && sameInlineCell(props, draft.value))
useDraftGuard(() => active.value && !draft.value?.saved && (busy.value || draft.value?.value !== input.value.value))
watch(active, (open, _, cleanup) => {
  if (open) cleanup(props.trackEditor())
})
function open() {
  draft.value = inlineDraft(props)
  error.value = ''
  void nextTick(() => control.value?.focus())
}
function close() {
  if (busy.value) return
  draft.value = undefined
  void nextTick(() => trigger.value?.focus())
}
async function save() {
  if (busy.value || props.blocked || !draft.value) return
  busy.value = true
  const result = await saveInline(props, draft.value, router)
  if (typeof result !== 'string') {
    draft.value.saved = true
    error.value = result.message
  } else error.value = result
  busy.value = false
  if (!error.value) close()
}
</script>

<template>
  <slot v-if="!inlineEnabled(props)" />
  <button v-else-if="!draft || !sameInlineCell(props, draft)" ref="trigger" :disabled="blocked || busy" class="flint-inline-trigger" type="button"
          :title="title" :aria-description="title" @click="open">
    <slot /><Icon name="pencil" />
  </button>
  <form v-else class="flint-inline-editor" data-grid-editing="" @submit.prevent="save" @keydown.esc.prevent="close">
    <select v-if="input.options" ref="control" v-model="draft.value" :disabled="busy || blocked || draft.saved" :required="field.required"
            :aria-label="input.label" :aria-invalid="!!error">
      <option v-if="input.canClear" value="">—</option>
      <option v-for="item in input.options" :key="item.value" :value="item.value">{{ item.label }}</option>
    </select>
    <input v-else ref="control" v-model="draft.value" :disabled="busy || blocked || draft.saved" :required="field.required"
           :inputmode="field.kind === 'integer' ? 'numeric' : undefined" :aria-label="input.label" :aria-invalid="!!error">
    <button class="flint-list-action" type="submit" :disabled="busy || blocked" :aria-label="t(draft.saved ? 'Refresh list' : 'Save')">
      <Icon :name="draft.saved ? 'refresh' : 'check'" />
    </button>
    <button class="flint-list-action" type="button" :disabled="busy" :aria-label="t('Cancel')" @click="close"><Icon name="close" /></button>
    <small v-if="error" class="flint-field-error" role="alert">{{ error }}</small>
  </form>
</template>
