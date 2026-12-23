import { router } from '@inertiajs/vue3'
import { onScopeDispose, ref, shallowRef, toValue, unref, watch, type MaybeRefOrGetter, type Ref, type ShallowRef } from 'vue'

import { guardEditor } from '../shared/editorGuard.ts'
import { createCommandEditorState, type CommandEditorOptions } from '../shared/commandEditor.ts'
import type { SectionDescriptor, Values } from '../shared/contracts.ts'
import { createPanelRequest } from '../shared/panelRequest.ts'
import { createSectionEditorState, sectionIdentity, type StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import { createWriteState, type WriteStateOptions } from '../shared/writeState.ts'
export { useLocale } from './locale.ts'

export type { PanelRequestResult } from '../shared/panelRequest.ts'

export function usePanelRequest<T = unknown>() {
  const data = shallowRef<T | undefined>(undefined) as ShallowRef<T | undefined>
  const status = ref<number | undefined>(undefined)
  const loading = ref(false)
  const error = ref('')
  const request = createPanelRequest<T>(change => {
    if ('data' in change) data.value = change.data
    if ('status' in change) status.value = change.status
    if (change.error !== undefined) error.value = change.error
    if (change.loading !== undefined) loading.value = change.loading
  })
  onScopeDispose(request.abort)
  return { ...request, data, status, loading, error }
}

export function useWriteState<TConflict = unknown>(options?: WriteStateOptions) {
  const engine = createWriteState<TConflict>(options)
  const state = shallowRef(engine.getState())
  onScopeDispose(engine.subscribe(() => { state.value = engine.getState() }))
  return {
    state,
    markDirty: engine.markDirty,
    markClean: engine.markClean,
    clearError: engine.clearError,
    setConfirmation: engine.setConfirmation,
    isOverlapping: engine.isOverlapping,
    runPreview: engine.runPreview,
    runWrite: engine.runWrite,
    resolveConflict: engine.resolveConflict,
    acknowledge: engine.acknowledge,
    reset: engine.reset,
    abort: engine.abort,
  }
}

export function useSectionEditor(initial: SectionDescriptor | Ref<SectionDescriptor>, options?: StandaloneSectionOptions) {
  const editor = createSectionEditorState(unref(initial), options)
  const state = shallowRef(editor.getState())
  onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))
  watch(() => sectionIdentity(unref(initial)), () => editor.sync(unref(initial)), { flush: 'sync' })
  return {
    state,
    setValue: editor.setValue,
    load: editor.load,
    save: editor.save,
    resolveConflict: editor.resolveConflict,
    sync: editor.sync,
  }
}

export function useDraftGuard(active: MaybeRefOrGetter<boolean>) {
  watch(() => toValue(active), (enabled, _, cleanup) => {
    if (enabled) cleanup(guardEditor(router))
  }, { immediate: true })
}

export function useCommandEditor(initial: Values, options: CommandEditorOptions) {
  const editor = createCommandEditorState(initial, options)
  const state = shallowRef(editor.getState())
  onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))
  return {
    state,
    setValue: editor.setValue,
    preview: editor.preview,
    confirm: editor.confirm,
    retry: editor.retry,
    reset: editor.reset,
  }
}
