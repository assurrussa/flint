<script setup lang="ts">
import { rowActionTrigger } from '../shared/list.ts'
import type { ActionControl } from '../shared/recordActions.ts'
import { useLocale } from './locale.ts'
import Icon from './Icon.vue'

const { t } = useLocale()
defineProps<{ controls: ActionControl[], blocked: boolean, menu?: boolean }>()
const emit = defineEmits<{ start: [control: ActionControl, trigger: HTMLElement] }>()
</script>

<template>
  <button v-for="control in controls" :key="control.action.key" type="button" class="flint-record-action"
          :class="menu ? ['flint-list-action', { 'flint-list-action-danger': control.action.danger }]
            : ['flint-button', control.action.danger ? 'flint-button-danger' : 'flint-button-secondary']"
          :disabled="blocked || !!control.disabled" :title="control.disabled" :aria-label="control.label"
          :data-flint-tooltip="!control.disabled && control.action.tooltip ? t(control.action.tooltip) : undefined"
          :aria-description="control.disabled" :aria-haspopup="control.confirm || control.action.form ? 'dialog' : undefined"
          @click="emit('start', control, rowActionTrigger($event.currentTarget as HTMLElement))">
    <Icon v-if="control.icon" :name="control.icon" />
    <span>{{ control.label }}<small v-if="control.disabled">{{ control.disabled }}</small></span>
  </button>
</template>
