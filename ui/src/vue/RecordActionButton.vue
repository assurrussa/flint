<script setup lang="ts">
import { computed, onScopeDispose, shallowRef } from 'vue'

import { actionButtonView, createActionButton, type RecordActionButtonProps } from '../shared/actionButton.ts'
import ActionDialog from './ActionDialog.vue'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'

const props = defineProps<RecordActionButtonProps>()
const { locale, t } = useLocale()
const actions = createActionButton()
const state = shallowRef(actions.getState())
onScopeDispose(actions.subscribe(() => { state.value = actions.getState() }))
const view = computed(() => actionButtonView(props, locale.value.language, state.value.pending))
const control = computed(() => view.value?.control)
</script>

<template>
  <span v-if="state.retry || view?.stale" class="flint-action-retry">
    <span role="alert">{{ t(state.message ?? 'Refresh the list to review the changed selection.') }}</span>
    <button type="button" class="flint-button flint-button-secondary" :disabled="state.busy"
      @click="actions.refresh(props)">{{ t('Refresh list') }}</button>
  </span>
  <template v-else>
    <span v-if="state.message" role="alert">{{ t(state.message) }}</span>
    <button v-if="control" type="button" class="flint-record-action flint-button"
      :class="control.action.danger ? 'flint-button-danger' : 'flint-button-secondary'"
      :disabled="state.busy || !!control.disabled" :title="control.disabled" :aria-label="control.label"
      :data-flint-tooltip="!control.disabled && control.action.tooltip ? t(control.action.tooltip) : undefined"
      :aria-description="control.disabled" aria-haspopup="dialog"
      @click="actions.begin(props, $event.currentTarget as HTMLElement)">
      <Icon v-if="control.icon" :name="control.icon" />
      <span>{{ control.label }}<small v-if="control.disabled">{{ control.disabled }}</small></span>
    </button>
  </template>
  <ActionDialog v-if="state.draft" :draft="state.draft" :busy="state.busy" :focus-fallback="focusFallback"
    @cancel="actions.cancel" @change="actions.change" @submit="actions.submit(props)" />
</template>
