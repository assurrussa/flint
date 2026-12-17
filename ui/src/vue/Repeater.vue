<script setup lang="ts">
import { computed } from 'vue'
import { requiredColumn, type RepeatTable } from '../shared/repeater.ts'
import ComputedField from './ComputedField.vue'
import { useLocale } from './locale.ts'
import Icon from './Icon.vue'
import '../shared/repeater.css'

const props = defineProps<{ view: RepeatTable, prefix: string }>()
const { t } = useLocale()
const group = computed(() => props.view.group)
const id = computed(() => props.prefix + 'group-' + group.value.key)
</script>

<template>
  <section class="flint-repeater" :aria-labelledby="id">
    <h3 :id="id"><span :data-required="view.actions && group.min > 0 ? '' : undefined">{{ view.label }}</span> <small aria-hidden="true">{{ view.rows.length }}</small></h3>
    <p v-if="view.error" data-field-invalid="" class="flint-field-error">{{ view.error }}</p>
    <table v-if="view.rows.length" :aria-labelledby="id">
      <thead><tr>
        <th v-for="(text, index) in view.headers" :key="index" scope="col"
          :data-required="requiredColumn(view, index) ? '' : undefined">{{ text }}</th>
        <th v-if="view.actions" class="flint-repeat-actions" scope="col">{{ t('Actions') }}</th>
      </tr></thead>
      <tbody>
        <tr v-for="(row, index) in view.rows" :key="row.uid" class="flint-repeat-row">
          <td v-for="(cell, i) in row.cells" :key="cell.field.key">
            <template v-if="!cell.field.concealed">
              <slot v-if="cell.text === undefined" :cell="cell" :uid="row.uid" />
              <ComputedField v-else :label="view.headers[i]" :text="cell.text" :error="cell.error"
                             :id="id + '-' + row.uid + '-' + cell.field.key" />
            </template>
          </td>
          <td v-if="view.actions">
            <p v-if="row.error" class="flint-field-error" data-field-invalid="">{{ row.error }}</p>
            <div class="flint-repeat-actions">
              <template v-if="group.reorderable">
                <button type="button" class="flint-icon-button" :aria-label="t('Move up')" :title="t('Move up')"
                        :disabled="view.busy || !index" @click="view.actions(group, index, 'up')"><Icon name="chevron" /></button>
                <button type="button" class="flint-icon-button" :aria-label="t('Move down')" :title="t('Move down')"
                        :disabled="view.busy || index === view.rows.length - 1" @click="view.actions(group, index, 'down')"><Icon name="chevron" /></button>
              </template>
              <button type="button" class="flint-icon-button" :aria-label="t('Remove item')" :title="t('Remove item')"
                      :disabled="view.busy" @click="view.actions(group, index, 'remove')"><Icon name="trash" /></button>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
    <button v-if="view.actions" type="button" class="flint-button flint-button-secondary"
            :disabled="view.busy || view.rows.length >= group.max" @click="view.actions(group, 0, 'add')">
      <Icon name="plus" />{{ t('Add item') }}
    </button>
    <p v-else-if="!view.rows.length">{{ t('No records found.') }}</p>
  </section>
</template>
