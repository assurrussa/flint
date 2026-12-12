<script setup lang="ts">
import { onMounted, onScopeDispose, ref, watch } from 'vue'

import type { EditorValue } from '../shared/contracts.ts'
import { focusInvalidEditorField } from '../shared/editor.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { actionFields, type ActionDraft } from '../shared/recordActions.ts'
import EditorField from './EditorField.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ draft: ActionDraft, busy: boolean }>()
const emit = defineEmits<{ cancel: [], submit: [], change: [key: string, value: EditorValue] }>()
const { locale, t } = useLocale()
const dialog = ref<HTMLDialogElement>()
const form = ref<HTMLFormElement>()
let dispose: (() => void) | undefined
onMounted(() => { dispose = openFormDialog(dialog.value!, () => emit('cancel'), props.draft.trigger) })
onScopeDispose(() => dispose?.())
watch([() => props.draft.validation, () => props.busy], ([validation, busy]) => {
  if (validation && !busy && form.value) focusInvalidEditorField(form.value)
}, { flush: 'post' })
</script>

<template>
  <dialog ref="dialog" class="flint-editor-dialog flint-action-dialog" data-surface="modal" data-size="sm"
          aria-labelledby="flint-action-title">
    <div class="flint-edit">
      <header class="flint-heading"><h1 id="flint-action-title">{{ draft.control.title }}</h1></header>
      <form ref="form" class="flint-panel flint-form" @submit.prevent="emit('submit')">
        <p v-if="draft.message" role="alert" data-validation-summary tabindex="-1" class="flint-field-error">{{ t(draft.message) }}</p>
        <EditorField v-for="{ field, value, error, choices } in actionFields(draft, locale.language)" :key="field.key"
          prefix="action-" :field="field" :choices="choices" allow-empty-selection :model-value="value" :error="error"
          :disabled="busy || !!field.inactive" :read-only-file="false" @update:model-value="emit('change', field.key, $event)" />
        <footer class="flint-actions flint-editor-actions">
          <button class="flint-button flint-button-secondary" type="button" :disabled="busy" @click="emit('cancel')">{{ t('Close') }}</button>
          <button class="flint-button" :class="{ 'flint-confirm-danger': draft.control.action.danger }" type="submit"
                  :disabled="busy">{{ draft.control.label }}</button>
        </footer>
      </form>
    </div>
  </dialog>
</template>
