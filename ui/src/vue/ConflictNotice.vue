<script setup lang="ts">
import { computed } from 'vue'

import type { Field } from '../shared/contracts.ts'
import { editorHasChanges, editorUploadsReady, type EditorState } from '../shared/editor.ts'
import { display } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

const props = defineProps<{ fields: Field[], state: EditorState }>()
defineEmits<{ apply: [event: MouseEvent] }>()
const { locale, t } = useLocale()
const conflict = computed(() => props.state.conflict)
const deleting = computed(() => conflict.value?.operation === 'delete')
const compared = computed(() => {
  if (!props.state.conflict) return []
  const current = props.state.conflict.record.values
  return props.fields.filter(field => Object.hasOwn(current, field.key)
    || (!deleting.value && (Object.hasOwn(props.state.changed, field.key) || Object.hasOwn(props.state.files, field.key) || Object.hasOwn(props.state.tus, field.key))))
})
</script>

<template>
  <section v-if="conflict" class="flint-conflict" role="alert">
    <h2>{{ t('Record changed') }}</h2>
    <p>{{ t(deleting ? 'Review the current record before deleting it.' : 'Compare your changes with the current record.') }}</p>
    <div v-if="compared.length" class="flint-table-wrap">
      <table class="flint-table">
        <thead>
          <tr>
            <th scope="col">{{ t('Field') }}</th>
            <th scope="col">{{ t('Current value') }}</th>
            <th v-if="!deleting" scope="col">{{ t('Your change') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="field in compared" :key="field.key">
            <th scope="row">{{ localized(locale.language, field.label, field.labels) }}</th>
            <td>{{ display(conflict.record.values[field.key], locale.language) }}</td>
            <td v-if="!deleting">{{ display(state.tus[field.key]?.name ?? state.files[field.key]?.name ?? state.changed[field.key], locale.language) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <button type="button" class="flint-button" :class="{ 'flint-button-danger': deleting }"
            :disabled="state.busy || (!deleting && (!editorHasChanges('edit', state) || !editorUploadsReady(state)))"
            @click="$emit('apply', $event)">
      {{ t(deleting ? 'Delete current record' : 'Apply my changes') }}
    </button>
  </section>
</template>
