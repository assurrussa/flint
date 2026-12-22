<script setup lang="ts">
import { onUnmounted, ref, shallowRef } from 'vue'
import { createAssistant, type Assistant as Config } from '../shared/assistant.ts'
import { assistantPath } from '../shared/icons.ts'
import Modal from './Modal.vue'
import { useLocale } from './locale.ts'

const props = defineProps<{ config: Config }>()
const { t } = useLocale()
const open = ref(false)
const editor = createAssistant(props.config, () => { state.value = editor.state() })
const state = shallowRef(editor.state())
onUnmounted(editor.reset)
function close() {
  editor.select(0, '')
  open.value = false
}
</script>

<template>
  <button type="button" class="flint-icon-button" :aria-label="t('Assistant')" :data-flint-tooltip="t('Assistant')"
          @click="open = true">
      <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor"
           stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">
        <path :d="assistantPath" />
      </svg>
    </button>
  <Modal :open="open" :title="t('Assistant')" @close="close">
    <div class="flint-assistant">
      <label>{{ t('Task') }}
        <select class="flint-select" :value="state.tool" :disabled="state.busy" @change="editor.select(Number(($event.target as HTMLSelectElement).value), '')">
          <option v-for="(item, i) in config.tools" :key="i" :value="i">{{ t(item.task) }} · {{ item.resource }} / {{ item.field }}</option>
        </select>
      </label>
      <label>{{ t('Record ID') }}
        <input class="flint-input" type="text" :value="state.id" :disabled="state.busy"
          @input="editor.select(state.tool, ($event.target as HTMLInputElement).value, state.locale)">
      </label>
      <small v-if="state.current?.canBatch">{{ t('Separate record IDs with commas (up to 10).') }}</small>
      <label v-if="state.current?.locales?.length">{{ t('Language') }}
        <select class="flint-select" :value="state.locale" :disabled="state.busy" @change="editor.select(state.tool, state.id, ($event.target as HTMLSelectElement).value)">
          <option v-for="key in state.current.locales" :key="key">{{ key }}</option>
        </select>
      </label>
      <button class="flint-button" type="button" :disabled="state.busy || !state.id.trim()" @click="editor.submit(false)">{{ t('Generate draft') }}</button>
      <div v-if="state.result" class="flint-ai-preview">
        <template v-if="state.result.records">
          <div v-for="(change, index) in state.result.changes" :key="index">
            <strong>{{ change.label }}</strong>
            <p><del>{{ String(change.before) }}</del></p>
            <p>{{ String(change.after) }}</p>
          </div>
          <p v-if="!state.result.changes?.length">{{ t('No changes to save.') }}</p>
        </template>
        <template v-else>
          <del v-for="(change, index) in state.result.changes" :key="index">{{ String(change.before) }}</del>
          <p>{{ state.result.text }}</p>
        </template>
        <button v-if="state.current?.canApply && state.result.changes?.length" type="button" class="flint-button"
          :disabled="state.busy" @click="editor.submit(true)">{{ t('Confirm changes') }}</button>
      </div>
      <div role="status">{{ state.busy ? t('Loading…') : state.message && t(state.message) }}</div>
    </div>
  </Modal>
</template>
