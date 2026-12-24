<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, useId, watch } from 'vue'

import type { EditorValue } from '../shared/contracts.ts'
import { focusInvalidEditorField } from '../shared/editor.ts'
import { openActionDialog } from '../shared/presentation.ts'
import { actionFields, actionSummary, type ActionDraft } from '../shared/recordActions.ts'
import EditorField from './EditorField.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ draft: ActionDraft, busy: boolean, focusFallback?: () => HTMLElement | null }>()
const emit = defineEmits<{ cancel: [], submit: [], change: [key: string, value: EditorValue] }>()
const { locale, t } = useLocale()
const dialog = ref<HTMLDialogElement>()
const form = ref<HTMLFormElement>()
const id = useId()
const summary = computed(() => actionSummary(props.draft))
let dispose: (() => void) | undefined
onMounted(() => { dispose = openActionDialog(dialog.value!, () => emit('cancel'), props.draft.trigger, props.focusFallback) })
onScopeDispose(() => dispose?.())
watch([() => props.draft.validation, () => props.busy], ([validation, busy]) => {
  if (validation && !busy && form.value) focusInvalidEditorField(form.value)
}, { flush: 'post' })
</script>

<template>
  <dialog ref="dialog" class="flint-editor-dialog flint-action-dialog" data-surface="modal" data-size="sm"
          :aria-labelledby="id">
    <div class="flint-edit">
      <header class="flint-heading"><h1 :id="id">{{ draft.control.title }}</h1></header>
      <form ref="form" class="flint-panel flint-form" @submit.prevent="emit('submit')">
        <div v-if="draft.previousCount !== undefined" class="flint-conflict" role="alert" tabindex="-1"
             :data-validation-summary="draft.message ? undefined : ''">
          <h2>{{ t('The selection changed.') }}</h2>
          <p>{{ t('No changes were made. Review the updated selection before confirming.') }}</p>
          <div>{{ t('Previously selected: {count}', { count: draft.previousCount }) }}</div>
          <strong>{{ t('Available now: {count}', { count: draft.control.records.length }) }}</strong>
        </div>
        <div class="flint-action-selection">
          <strong v-if="!draft.control.row && draft.previousCount === undefined">{{ t('Records to update: {count} of {total}', {
            count: draft.control.records.length, total: summary.total,
          }) }}</strong>
          <div v-if="summary.visible.length" class="flint-action-ids">
            <span v-for="row in summary.visible" :key="row.id">#{{ row.id }}</span>
          </div>
          <details v-if="summary.remaining.length">
            <summary>{{ t('Show {count} more', { count: summary.remaining.length }) }}</summary>
            <div class="flint-action-ids"><span v-for="row in summary.remaining" :key="row.id">#{{ row.id }}</span></div>
          </details>
          <details v-if="draft.control.skipped.length">
            <summary>{{ t('Skipped {count}', { count: draft.control.skipped.length }) }}</summary>
            <div v-for="item in summary.excluded" :key="item.id">#{{ item.id }} · {{ item.reason }}</div>
            <div v-if="summary.hidden">{{ t('Unavailable: {count}', { count: summary.hidden }) }}</div>
          </details>
        </div>
        <p v-if="draft.message" role="alert" data-validation-summary tabindex="-1" class="flint-field-error">{{ t(draft.message) }}</p>
        <EditorField v-for="{ field, value, error, choices, searchUrl } in actionFields(draft, locale.language)" :key="field.key"
          :prefix="id + '-'" :field="field" :choices="choices" :search-url="searchUrl" allow-empty-selection :model-value="value" :error="error"
          :disabled="busy || !!field.inactive" :read-only-file="false" @update:model-value="emit('change', field.key, $event)" />
        <footer class="flint-actions flint-editor-actions">
          <button class="flint-button flint-button-secondary" type="button" :disabled="busy" @click="emit('cancel')">{{ t('Close') }}</button>
          <button class="flint-button" :class="{ 'flint-confirm-danger': draft.control.action.danger }" type="submit"
                  :disabled="busy || !!draft.control.disabled">{{ draft.control.label }}</button>
        </footer>
      </form>
    </div>
  </dialog>
</template>
