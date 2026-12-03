<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed, onScopeDispose, shallowRef } from 'vue'

import type { FormProps } from '../shared/contracts.ts'
import { createEditor, formFields } from '../shared/editor.ts'
import { localized, localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import ConflictNotice from './ConflictNotice.vue'
import EditorField from './EditorField.vue'
import Shell from './Shell.vue'

const props = defineProps<FormProps>()
const editor = createEditor(props, location => router.visit(location))
const state = shallowRef(editor.getState())
onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))
const { locale, t } = useLocale()
const title = computed(() => t(props.mode === 'create' ? 'New record' : 'Edit record'))
const message = computed(() => localizedError(locale.value.language, state.value.message, state.value.code, state.value.params))

function remove() {
  if (window.confirm(t('Delete this record?'))) void editor.submit('delete')
}

function apply() {
  if (state.value.conflict) void editor.submit(state.value.conflict.operation, true)
}
</script>

<template>
  <Shell v-bind="props" :title="title" :active="resource.url">
    <div class="flint-edit">
      <Link class="flint-link-back" :href="resource.url">{{ localized(locale.language, resource.title, resource.titles) }}</Link>
      <header class="flint-heading"><h1>{{ title }}</h1></header>
      <form class="flint-panel flint-form" @submit.prevent="editor.submit('save')">
        <p v-if="message" class="flint-alert" role="alert">{{ message }}</p>
        <EditorField v-for="field in formFields(props)" :key="field.key" :field="field"
                     :model-value="state.values[field.key]" :error="localizedError(locale.language, state.errors[field.key], state.errorCodes[field.key], state.errorParams[field.key])" :disabled="state.busy"
                     @update:model-value="editor.set(field.key, $event)" />
        <ConflictNotice :fields="resource.fields" :state="state" @apply="apply" />
        <div class="flint-actions">
          <button class="flint-button" type="submit" :disabled="state.busy || !!state.conflict">{{ t('Save') }}</button>
          <Link :href="resource.url">{{ t('Cancel') }}</Link>
          <button v-if="deleteUrl" class="flint-button flint-button-danger" type="button"
                  :disabled="state.busy || !!state.conflict" @click="remove">{{ t('Delete') }}</button>
        </div>
      </form>
    </div>
  </Shell>
</template>
