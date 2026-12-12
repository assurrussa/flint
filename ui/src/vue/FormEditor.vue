<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { computed, onScopeDispose, shallowRef, watch } from 'vue'

import type { FormProps } from '../shared/contracts.ts'
import { createEditor, editorHasChanges, editorMessage, editorUploadsReady, focusInvalidEditorField, formBreadcrumbs, formFields } from '../shared/editor.ts'
import { localized, localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import ConflictNotice from './ConflictNotice.vue'
import EditorField from './EditorField.vue'
import Shell from './Shell.vue'

const props = defineProps<FormProps>()
const editor = createEditor(props, location => router.visit(location), router)
const state = shallowRef(editor.getState())
onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))
const { locale, t } = useLocale()
const title = computed(() => t(props.mode === 'create' ? 'New record' : 'Edit record'))
const message = computed(() => editorMessage(locale.value.language, state.value))
const form = shallowRef<HTMLFormElement | null>(null)
let focusedValidation = 0
watch(state, (next) => {
  if (!next.busy && next.validation > focusedValidation && form.value) {
    focusedValidation = next.validation
    focusInvalidEditorField(form.value)
  }
}, { flush: 'post' })

function apply(event: MouseEvent) {
  if (state.value.conflict?.operation === 'delete') void editor.remove(true, event.currentTarget as HTMLElement)
  else void editor.submit('save', true)
}
</script>

<template>
  <Shell v-bind="props" :breadcrumbs="formBreadcrumbs(props, editor.correctEmptyPage)" :title="title" :active="resource.url">
    <div class="flint-edit">
      <a class="flint-link-back" :href="backUrl ?? resource.url" @click="editor.leave">{{ localized(locale.language, resource.title, resource.titles) }}</a>
      <header class="flint-heading">
        <h1>{{ title }}</h1>
        <div v-if="formLinks?.length" class="flint-actions">
          <a v-for="link in formLinks" :key="link.url" class="flint-button flint-button-secondary" :href="link.url"
             :target="link.newTab ? '_blank' : undefined" :rel="link.newTab ? 'noopener' : undefined"
             @click="link.newTab || editor.leave($event, link.url)">{{ localized(locale.language, link.title, link.titles) }}</a>
        </div>
      </header>
      <form ref="form" class="flint-panel flint-form" @submit.prevent="submitUrl && editor.submit('save')">
        <p v-if="message" class="flint-alert" tabindex="-1" :data-validation-summary="state.code === 'check_fields' ? '' : undefined">{{ message }}</p>
        <EditorField v-for="field in formFields(props, true)" :key="field.key" :field="field" :choices="choices?.[field.key]" :images="richTextImages?.[field.key]" :video-choices-url="richTextVideoChoices?.[field.key]" :media-upload="richTextUploads?.[field.key]" :search-url="choiceSearchUrls?.[field.key]"
                     :model-value="state.values[field.key]" :error="localizedError(locale.language, state.errors[field.key], state.errorCodes[field.key], state.errorParams[field.key])" :disabled="state.busy || !submitUrl || ((mode === 'create' || field.update) && field.upload?.mode === 'tus' && !tusUploads?.[field.key])"
                     :read-only-file="mode === 'edit' && !field.update"
                     :removal="editor.fileRemovalState(field)" :can-process="!!tusUploads?.[field.key]?.processingMetadata"
                     :processing-required="tusUploads?.[field.key]?.processingRequired"
                     :retry-processing="fileProcessing?.[field.key]?.retryUrl ? () => editor.retrySavedProcessing(field.key) : undefined"
                     :pending="editor.pendingUpload(field.key)" @adopt="editor.adoptPendingUpload(field.key)"
                     @toggle-removal="editor.toggleFileRemoval(field)"
                     :selected-file="state.files[field.key]?.name" :upload="state.tus[field.key]" :saved-processing="state.savedProcessing[field.key]" @retry="editor.retryFile(field.key)"
                     @update:model-value="editor.set(field.key, $event)" @file="(file, processing) => editor.setFile(field.key, file, processing)" />
        <ConflictNotice :fields="resource.fields" :state="state" @apply="apply" />
        <div class="flint-actions">
          <button v-if="submitUrl" class="flint-button" type="submit" :disabled="state.busy || !!state.conflict || !editorHasChanges(mode, state) || !editorUploadsReady(state)">
            {{ t('Save') }}
          </button>
          <a :href="backUrl ?? resource.url" @click="editor.leave">{{ t('Cancel') }}</a>
          <button v-if="deleteUrl" class="flint-button flint-button-danger" type="button"
                  :disabled="state.busy || !!state.conflict" @click="editor.remove(false, $event.currentTarget as HTMLElement)">{{ t(resource.softDelete ? 'Move to trash' : 'Delete') }}</button>
        </div>
      </form>
    </div>
  </Shell>
</template>
