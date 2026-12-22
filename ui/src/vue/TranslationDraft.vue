<script setup lang="ts">
import { computed, onUnmounted, shallowRef } from 'vue'
import { translationEditor, type TranslationTarget } from '../shared/assistant.ts'
import { textLimit } from '../form/length.ts'
import { useLocale } from './locale.ts'
const props = defineProps<{ target: TranslationTarget, maxLength?: number }>()
const emit = defineEmits<{ accept: [value: string] }>()
const { t } = useLocale()
const editor = translationEditor(props.target, () => { state.value = editor.get() })
const state = shallowRef(editor.get())
const limit = computed(() => textLimit({ maxLength: props.maxLength }, state.value.draft, false, t))
onUnmounted(editor.dispose)
</script>

<template>
  <div class="flint-translation">
    <button v-if="state.draft === undefined && !state.busy" type="button" class="flint-button flint-button-secondary"
            @click="editor.generate">{{ t('Translate saved text') }} · {{ target.sourceLocale }} → {{ target.locale }}</button>
    <template v-if="state.draft !== undefined">
      <label>{{ t('Translation draft') }}<textarea rows="3" :value="state.draft" @input="editor.change(($event.target as HTMLTextAreaElement).value)" /></label>
      <small v-if="limit?.over" role="alert">{{ limit.label }}</small>
      <button type="button" class="flint-button" :disabled="!state.draft.trim() || limit?.over"
              @click="emit('accept', state.draft); editor.cancel()">{{ t('Use draft') }}</button>
    </template>
    <button v-if="state.busy || state.draft !== undefined" type="button" class="flint-button flint-button-secondary"
            @click="editor.cancel">{{ t('Cancel') }}</button>
    <span role="status">{{ state.busy ? t('Loading…') : state.message && t(state.message) }}</span>
  </div>
</template>
