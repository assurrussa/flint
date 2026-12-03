<script setup lang="ts">
import { Link, router } from '@inertiajs/vue3'
import { computed, onScopeDispose, shallowRef } from 'vue'

import type { FormProps } from '../shared/contracts.ts'
import { createEditor, formFields } from '../shared/editor.ts'
import ConflictNotice from './ConflictNotice.vue'
import EditorField from './EditorField.vue'
import Shell from './Shell.vue'

const props = defineProps<FormProps>()
const editor = createEditor(props, location => router.visit(location))
const state = shallowRef(editor.getState())
onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))
const title = computed(() => props.mode === 'create' ? 'New record' : 'Edit record')

function remove() {
  if (window.confirm('Delete this record?')) void editor.submit('delete')
}

function apply() {
  if (state.value.conflict) void editor.submit(state.value.conflict.operation, true)
}
</script>

<template>
  <Shell :appearance="appearance" :navigation="navigation" :home-url="homeUrl" :title="title" :active="resource.url">
    <div class="flint-edit">
      <Link class="flint-link-back" :href="resource.url">{{ resource.title }}</Link>
      <header class="flint-heading"><h1>{{ title }}</h1></header>
      <form class="flint-panel flint-form" @submit.prevent="editor.submit('save')">
        <p v-if="state.message" class="flint-alert" role="alert">{{ state.message }}</p>
        <EditorField v-for="field in formFields(props)" :key="field.key" :field="field"
                     :model-value="state.values[field.key]" :error="state.errors[field.key]" :disabled="state.busy"
                     @update:model-value="editor.set(field.key, $event)" />
        <ConflictNotice :fields="resource.fields" :state="state" @apply="apply" />
        <div class="flint-actions">
          <button class="flint-button" type="submit" :disabled="state.busy || !!state.conflict">Save</button>
          <Link :href="resource.url">Cancel</Link>
          <button v-if="deleteUrl" class="flint-button flint-button-danger" type="button"
                  :disabled="state.busy || !!state.conflict" @click="remove">Delete</button>
        </div>
      </form>
    </div>
  </Shell>
</template>
