<script setup lang="ts">
import TableScroll from './TableScroll.vue'
import { computed } from 'vue'

import type { Field } from '../shared/contracts.ts'
import { editorHasChanges, editorUploadsReady, type EditorState } from '../shared/editor.ts'
import { wholeFormBlocked } from '../shared/sectionEditor.ts'
import { display } from '../shared/list.ts'
import { localized } from '../shared/locale.ts'
import { readonlyRows } from '../shared/repeater.ts'
import Repeater from './Repeater.vue'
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
    <TableScroll v-if="compared.length">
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
            <td>{{ display(conflict.record.values[field.key], locale.language, field.currency) }}</td>
            <td v-if="!deleting">{{ display(state.tus[field.key]?.name ?? state.files[field.key]?.name ?? state.changed[field.key], locale.language, field.currency) }}</td>
          </tr>
        </tbody>
      </table>
    </TableScroll>
    <template v-if="conflict.reopen">
      <div v-for="group in state.draft?.groups" :key="group.key">
        <template v-if="conflict.record.repeaters">
          <h3>{{ t('Current value') }}</h3>
          <Repeater prefix="current-" :view="readonlyRows(group, locale.language, conflict.record.repeaters[group.key])" />
        </template>
        <h3>{{ t('Your change') }}</h3>
        <Repeater v-if="state.draft" prefix="draft-" :view="readonlyRows(group, locale.language, state.draft.rows[group.key])" />
      </div>
      <p>{{ t('Reopen the record to edit the latest version.') }}</p>
    </template>
    <button v-else type="button" class="flint-button" :class="{ 'flint-button-danger': deleting }"
            :disabled="wholeFormBlocked(state) || (!deleting && (!editorHasChanges('edit', state) || !editorUploadsReady(state)))"
            @click="$emit('apply', $event)">
      {{ t(deleting ? 'Delete current record' : 'Apply my changes') }}
    </button>
  </section>
</template>
