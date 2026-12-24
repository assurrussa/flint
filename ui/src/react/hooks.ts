import { router } from '@inertiajs/react'
import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'

import { guardEditor } from '../shared/editorGuard.ts'
import { createCommandEditorState, type CommandEditorOptions } from '../shared/commandEditor.ts'
import type { SectionDescriptor, Values } from '../shared/contracts.ts'
import { createPanelRequest, type PanelRequestState } from '../shared/panelRequest.ts'
import { createSectionEditorState, sectionIdentity, type StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import { createWriteState, type WriteStateOptions } from '../shared/writeState.ts'
export { useLocale } from './locale.ts'

export type { PanelRequestResult } from '../shared/panelRequest.ts'

export function usePanelRequest<T = unknown>() {
  const [state, setState] = useState<PanelRequestState<T>>({
    data: undefined,
    status: undefined,
    loading: false,
    error: '',
  })
  const [request] = useState(() => createPanelRequest<T>(change => setState(current => ({ ...current, ...change }))))
  useEffect(() => request.abort, [request])
  return { ...request, ...state }
}

export function useWriteState<TConflict = unknown>(options?: WriteStateOptions) {
  const latestOptions = useRef(options)
  const [engine] = useState(() => createWriteState<TConflict>({
    get collectionUrl() { return latestOptions.current?.collectionUrl },
    ids: () => latestOptions.current?.ids?.() ?? [],
    get notifyOnOutcome() { return latestOptions.current?.notifyOnOutcome },
  }))
  useLayoutEffect(() => {
    latestOptions.current = options
  })
  const state = useSyncExternalStore(engine.subscribe, engine.getState)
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

export function useSectionEditor(initial: SectionDescriptor, options?: StandaloneSectionOptions) {
  const latestOptions = useRef(options)
  const [editor] = useState(() => createSectionEditorState(initial, {
    get load() { return latestOptions.current?.load },
    get save() { return latestOptions.current?.save },
    get stoppedMessage() { return latestOptions.current?.stoppedMessage },
    onSaved: (section, result) => latestOptions.current?.onSaved?.(section, result),
    onRebased: section => latestOptions.current?.onRebased?.(section),
  }))
  const identity = useRef(sectionIdentity(initial))
  useLayoutEffect(() => {
    // Switch the transport and its target together, before any input can be sent.
    latestOptions.current = options
    const nextIdentity = sectionIdentity(initial)
    if (identity.current !== nextIdentity) {
      identity.current = nextIdentity
      editor.sync(initial)
    }
  })
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  return {
    state,
    setValue: editor.setValue,
    load: editor.load,
    save: editor.save,
    resolveConflict: editor.resolveConflict,
    sync: editor.sync,
  }
}

export function useDraftGuard(active: boolean) {
  useLayoutEffect(() => active ? guardEditor(router) : undefined, [active])
}

export function useCommandEditor(initial: Values, options: CommandEditorOptions) {
  const latestOptions = useRef(options)
  const [editor] = useState(() => createCommandEditorState(initial, {
    preview: request => latestOptions.current.preview(request),
    apply: request => latestOptions.current.apply(request),
    idempotent: options.idempotent,
  }))
  useLayoutEffect(() => {
    latestOptions.current = options
  })
  const state = useSyncExternalStore(editor.subscribe, editor.getState)
  return {
    state,
    setValue: editor.setValue,
    preview: editor.preview,
    confirm: editor.confirm,
    retry: editor.retry,
    reset: editor.reset,
  }
}
