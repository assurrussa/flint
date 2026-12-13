<script setup lang="ts">
import { computed, onMounted, onScopeDispose, ref, shallowRef } from 'vue'

import { createImportPreview, importView, type ImportOptions } from '../shared/importPreview.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { useLocale } from './locale.ts'
import '../shared/importPreview.css'

const props = defineProps<ImportOptions & { trigger: HTMLButtonElement }>()
const emit = defineEmits<{ close: [] }>()
const { locale, t } = useLocale()
const dialog = ref<HTMLDialogElement>()
const controller = createImportPreview(props)
const state = shallowRef(controller.getState())
onScopeDispose(controller.subscribe(() => { state.value = controller.getState() }))
const view = computed(() => importView(state.value, props, locale.value.language))
const preview = computed(() => state.value.preview)
let close: (() => void) | undefined
onMounted(() => { close = openFormDialog(dialog.value!, () => emit('close'), props.trigger) })
onScopeDispose(() => { controller.dispose(); close?.() })
</script>

<template>
  <dialog ref="dialog" class="flint-editor-dialog flint-import" data-surface="modal" data-size="lg"
          aria-labelledby="flint-import-title">
    <div class="flint-edit">
      <header class="flint-heading"><h1 id="flint-import-title">{{ t('Import preview') }}</h1></header>
      <form class="flint-form" @submit.prevent="controller.preview()">
        <div class="flint-field">
          <label for="flint-import-file">{{ t('Choose a file') }}</label>
          <input id="flint-import-file" type="file" :accept="view.accept" aria-describedby="flint-import-hint"
                 @change="controller.select(($event.currentTarget as HTMLInputElement).files?.[0])">
          <small id="flint-import-hint">{{ view.formats }}{{ view.limit ? ' · ' + view.limit : '' }} · {{ t('Preview only. No records will change.') }}</small>
        </div>
        <section v-if="state.columns" class="flint-import-mapping">
          <h2>{{ t('Match columns') }}</h2>
          <p v-if="view.columnError" role="alert" class="flint-field-error">{{ view.columnError }}</p>
          <p v-else-if="!view.complete">{{ t('Choose a different column for each field.') }}</p>
          <div class="flint-import-fields">
            <div v-for="field in view.fields" :key="field.key" class="flint-field">
              <label :for="'flint-import-column-' + field.key">{{ field.label }}</label>
              <select :id="'flint-import-column-' + field.key" :value="field.column" :disabled="!!view.columnError"
                      @change="controller.assign(field.key, Number(($event.currentTarget as HTMLSelectElement).value))">
                <option value="0">{{ t('Choose column') }}</option>
                <option v-for="(header, i) in state.columns.headers" :key="i" :value="i + 1">{{ header }}</option>
              </select>
              <small v-if="field.column">{{ t('Example: {value}', { value: field.sample || '—' }) }}</small>
            </div>
          </div>
        </section>
        <p v-if="state.error" role="alert" class="flint-field-error">{{ t(state.error) }}</p>
        <p v-if="state.busy" role="status">{{ t('Checking file…') }}</p>
        <template v-if="preview">
          <dl class="flint-import-summary" aria-live="polite">
            <div v-for="[label, count] in view.summary" :key="label"><dt>{{ t(label) }}</dt><dd>{{ count }}</dd></div>
          </dl>
          <section class="flint-import-rows">
            <div class="flint-import-header">
              <h2>{{ t('Preview rows') }}</h2>
              <label class="flint-filter-toggle">
                <input type="checkbox" :checked="state.issuesOnly" @change="controller.filter(($event.currentTarget as HTMLInputElement).checked)">
                {{ t('Only rows with issues') }}
              </label>
            </div>
            <small v-if="preview.total > preview.rows.length">{{ t('Showing the first {count} of {total} rows.', {
              count: preview.rows.length, total: preview.total,
            }) }}</small>
            <div class="flint-import-scroll" tabindex="0">
              <table :aria-label="t('Preview rows')">
                <thead><tr><th>{{ t('Row') }}</th><th>{{ t('Status') }}</th>
                  <th v-for="field in view.fields" :key="field.key">{{ field.label }}</th>
                </tr></thead>
                <tbody>
                  <tr v-for="row in view.rows" :key="row.number">
                    <th scope="row">{{ row.number }}</th>
                    <td><span class="flint-record-badge" :data-tone="row.tone">{{ row.label }}</span></td>
                    <td v-for="field in view.fields" :key="field.key">{{ row.values[field.key] }}</td>
                  </tr>
                  <tr v-if="!view.rows?.length"><td :colspan="view.fields.length + 2">{{ t('No issues in these preview rows.') }}</td></tr>
                </tbody>
              </table>
            </div>
          </section>
          <section v-if="preview.errorCount > 0" class="flint-import-rows">
            <h2>{{ t('Row errors') }} ({{ preview.errorCount }})</h2>
            <small v-if="preview.errorCount > preview.errors.length">{{ t('Showing the first {count} errors.', { count: preview.errors.length }) }}</small>
            <div class="flint-import-scroll" tabindex="0">
              <table :aria-label="t('Row errors')">
                <thead><tr><th>{{ t('Row') }}</th><th>{{ t('Field') }}</th><th>{{ t('Error') }}</th></tr></thead>
                <tbody><tr v-for="(error, i) in view.errors" :key="i">
                  <th scope="row">{{ error.number }}</th><td>{{ error.field }}</td><td>{{ error.message }}</td>
                </tr></tbody>
              </table>
            </div>
          </section>
        </template>
        <footer class="flint-actions flint-editor-actions">
          <button type="button" class="flint-button flint-button-secondary" @click="emit('close')">{{ t('Close') }}</button>
          <button type="submit" class="flint-button" :disabled="!state.hasFile || state.busy || !view.complete">{{ t('Preview') }}</button>
        </footer>
      </form>
    </div>
  </dialog>
</template>
