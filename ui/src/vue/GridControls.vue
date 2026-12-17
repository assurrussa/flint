<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import type { GridColumn } from '../datagrid/contract.ts'
import GridLayoutEditor from '../datagrid/vue/GridLayoutEditor.vue'
import type { GridViews, GridViewSnapshot } from '../shared/gridControls.ts'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ grid: GridViews, state: GridViewSnapshot, columns: GridColumn[], busy: boolean }>()
const { t } = useLocale()
const id = useId()
const dialog = ref<HTMLDialogElement>()
const name = ref('')
const deleting = ref('')
const active = computed(() => props.state.views.find(view => view.id === props.state.active))
function option(key: string, label: string) { return label + (props.state.defaultID === key ? ' ★' : '') }
function open() {
  name.value = active.value?.name ?? ''
  deleting.value = ''
  dialog.value?.showModal()
}
</script>

<template>
  <select v-if="state.views.length" class="flint-grid-views" :aria-label="t('Saved views')" :value="state.modified ? '~' : state.active"
    :disabled="busy || state.busy" @change="grid.select(($event.target as HTMLSelectElement).value)">
    <option v-if="state.modified" value="~" disabled>{{ active?.name }} · {{ t('Modified view') }}</option>
    <option value="">{{ option('', t('Original view')) }}</option>
    <option v-for="view in state.views" :key="view.id" :value="view.id">{{ option(view.id, view.name) }}</option>
  </select>
  <button type="button" class="flint-button flint-button-secondary flint-list-tool" aria-haspopup="dialog"
    :aria-label="t('Customize view')" :title="t('Customize view')" :disabled="busy" @click="open">
    <Icon name="grid" /><span>{{ t('Customize view') }}</span>
  </button>
  <span v-if="state.error" role="alert" class="flint-grid-error">{{ t(state.error) }}</span>
  <dialog ref="dialog" class="flint-grid-dialog" :aria-labelledby="id">
    <header>
      <h2 :id="id">{{ t('Customize view') }}</h2>
      <button type="button" class="flint-list-action" :aria-label="t('Close')" @click="dialog?.close()"><Icon name="close" /></button>
    </header>
    <div class="flint-grid-settings">
      <GridLayoutEditor :columns="columns" :layout="state.layout" :on-layout-change="grid.update" :translate="t" />
      <section v-if="state.canSave" class="flint-grid-saved">
        <h3>{{ active?.name ?? t('Saved views') }}</h3>
        <p>{{ t('Save columns, filters, search and sort together.') }}</p>
        <label class="flint-field">{{ t('View name') }}
          <input maxlength="80" v-model="name" />
        </label>
        <div class="flint-grid-options">
          <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy || !name.trim()"
            @click="grid.save(name.trim())">{{ t('Save as new') }}</button>
          <button v-if="state.active !== state.defaultID" type="button" class="flint-button flint-button-secondary"
            :disabled="state.busy" @click="grid.setDefault(state.active)">{{ t('Make default') }}</button>
          <template v-if="active?.personal">
            <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy || !name.trim() || name.trim() === active.name"
              @click="grid.rename(active.id, name.trim())">{{ t('Rename') }}</button>
            <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy"
              @click="grid.overwrite(active.id)">{{ t('Update view') }}</button>
            <template v-if="deleting === active.id">
              <button type="button" class="flint-button flint-button-danger" :disabled="state.busy"
                @click="deleting = ''; grid.remove(active.id)">{{ t('Confirm deletion') }}</button>
              <button type="button" class="flint-button flint-button-secondary" @click="deleting = ''">{{ t('Cancel') }}</button>
            </template>
            <button v-else type="button" class="flint-button flint-button-danger" :disabled="state.busy"
              @click="deleting = active.id">{{ t('Delete view') }}</button>
          </template>
        </div>
      </section>
    </div>
    <p v-if="state.error" role="alert" class="flint-grid-error">{{ t(state.error) }}</p>
    <footer>
      <button type="button" class="flint-button flint-button-secondary" @click="grid.reset()">{{ t('Reset layout') }}</button>
      <button type="button" class="flint-button" @click="dialog?.close()">{{ t('Done') }}</button>
    </footer>
  </dialog>
</template>
