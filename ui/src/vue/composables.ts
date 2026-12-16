import { router } from '@inertiajs/vue3'
import { onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue'

import { guardEditor } from '../shared/editorGuard.ts'
import { createCommandEditorState, type CommandEditorOptions } from '../shared/commandEditor.ts'
import type { SectionDescriptor, Values } from '../shared/contracts.ts'
import { panelRequest, type PanelRequestOptions } from '../shared/panelRequest.ts'
import { createSectionEditorState, type StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import { createWriteState, type WriteStateOptions } from '../shared/writeState.ts'
export { useLocale } from './locale.ts'

export interface PanelRequestResult<T> {
  response: Response
  data: T
  ok: boolean
  status: number
}

export function usePanelRequest<T = unknown>() {
  const data = shallowRef<T | undefined>(undefined)
  const status = ref<number | undefined>(undefined)
  const loading = ref(false)
  const error = ref('')
  let controller: AbortController | undefined
  let disposed = false
  let epoch = 0

  function abort() {
    epoch++
    controller?.abort()
    controller = undefined
    if (!disposed) loading.value = false
  }

  function reset() {
    abort()
    if (disposed) return
    data.value = undefined
    status.value = undefined
    error.value = ''
  }

  async function execute(url: string, options: PanelRequestOptions = {}): Promise<PanelRequestResult<T> | undefined> {
    controller?.abort()
    const request = new AbortController()
    controller = request
    const runEpoch = ++epoch
    if (options.signal) {
      if (options.signal.aborted) request.abort(options.signal.reason)
      else options.signal.addEventListener('abort', () => request.abort(options.signal?.reason), { once: true })
    }
    loading.value = true
    error.value = ''
    try {
      const result = await panelRequest<T>(url, { ...options, signal: request.signal })
      if (disposed || request.signal.aborted || epoch !== runEpoch) return undefined
      data.value = result.data
      status.value = result.response.status
      loading.value = false
      if (!result.response.ok) error.value = `Request failed with status ${result.response.status}`
      return { response: result.response, data: result.data, ok: result.response.ok, status: result.response.status }
    } catch (err) {
      if (disposed || request.signal.aborted || epoch !== runEpoch) return undefined
      loading.value = false
      error.value = err instanceof Error && err.message ? err.message : 'Request failed'
      return undefined
    } finally {
      if (controller === request) controller = undefined
    }
  }

  onScopeDispose(() => {
    disposed = true
    controller?.abort()
    controller = undefined
  })

  return { execute, abort, reset, data, status, loading, error }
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
  const resolveInitial = () => ('value' in initial && 'saveUrl' in initial.value ? initial.value : initial as SectionDescriptor)
  const editor = createSectionEditorState(resolveInitial(), options)
  const state = shallowRef(editor.getState())
  onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))
  if ('value' in initial) {
    watch(() => `${initial.value.key}:${initial.value.saveUrl}`, () => {
      editor.sync(initial.value)
    })
  }
  return {
    state,
    setValue: editor.setValue,
    load: editor.load,
    save: editor.save,
    resolveConflict: editor.resolveConflict,
    sync: editor.sync,
  }
}

export function useDraftGuard(active: () => boolean) {
  watch(active, (enabled, _, cleanup) => {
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
