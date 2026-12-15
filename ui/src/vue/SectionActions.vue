<script setup lang="ts">
import type { FieldGroup } from '../shared/presentation.ts'
import type { FormEditor } from '../shared/repeater.ts'
import { useLocale } from './locale.ts'

defineProps<{ controls: NonNullable<FieldGroup['controls']>, title: string, editor: FormEditor }>()
const { t } = useLocale()
</script>

<template>
  <div class="flint-section-actions" :data-section-key="controls.key">
    <section v-if="controls.conflict" role="alert" class="flint-conflict">
      <h2>{{ t('Section changed') }}</h2>
      <div class="flint-table-wrap">
        <table class="flint-table">
          <thead><tr>
            <th scope="col">{{ t('Field') }}</th><th scope="col">{{ t('Current value') }}</th><th scope="col">{{ t('Your change') }}</th>
          </tr></thead>
          <tbody>
            <tr v-for="row in controls.conflict" :key="row.key">
              <th scope="row">{{ row.label }}</th><td>{{ row.current }}</td><td>{{ row.mine }}</td>
            </tr>
          </tbody>
        </table>
      </div>
      <div class="flint-actions">
        <button type="button" class="flint-button flint-button-secondary" :disabled="controls.busy"
                @click="editor.resolveSection(controls.key, false)">{{ t('Use current values') }}</button>
        <button type="button" class="flint-button" :disabled="controls.busy"
                @click="editor.resolveSection(controls.key, true)">{{ t('Keep my changes') }}</button>
      </div>
    </section>
    <template v-else>
      <p v-if="controls.error && controls.message" role="alert" class="flint-alert">{{ t(controls.message) }}</p>
      <div class="flint-actions">
        <span role="status">{{ controls.saving ? t('Saving section…') : !controls.error && controls.message ? t(controls.message) : '' }}</span>
        <button type="button" class="flint-button flint-button-secondary" :disabled="controls.busy || !controls.dirty"
                @click="editor.saveSection(controls.key)">{{ t('Save {title}', { title }) }}</button>
      </div>
    </template>
  </div>
</template>
