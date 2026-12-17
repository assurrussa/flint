import { router } from '@inertiajs/react'
import { useCallback, useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'

import { guardEditor } from '../shared/editorGuard.ts'
import { createCommandEditorState, type CommandEditorOptions } from '../shared/commandEditor.ts'
import type { SectionDescriptor, Values } from '../shared/contracts.ts'
import { panelRequest, type PanelRequestOptions } from '../shared/panelRequest.ts'
import { createSectionEditorState, sectionIdentity, type StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import { createWriteState, type WriteStateOptions } from '../shared/writeState.ts'
export { useLocale } from './locale.ts'

export interface PanelRequestResult<T> {
  response: Response
  data: T
  ok: boolean
  status: number
}

export function usePanelRequest<T = unknown>() {
  const controller = useRef<AbortController | undefined>(undefined)
  const mounted = useRef(true)
  const epoch = useRef(0)
  const [data, setData] = useState<T | undefined>(undefined)
  const [status, setStatus] = useState<number | undefined>(undefined)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    mounted.current = true
    return () => {
      mounted.current = false
      controller.current?.abort()
    }
  }, [])

  const abort = useCallback(() => {
    epoch.current++
    controller.current?.abort()
    controller.current = undefined
    if (mounted.current) setLoading(false)
  }, [])

  const reset = useCallback(() => {
    abort()
    if (!mounted.current) return
    setData(undefined)
    setStatus(undefined)
    setError('')
  }, [abort])

  const execute = useCallback(async (url: string, options: PanelRequestOptions = {}): Promise<PanelRequestResult<T> | undefined> => {
    controller.current?.abort()
    const request = new AbortController()
    controller.current = request
    const runEpoch = ++epoch.current
    if (options.signal) {
      if (options.signal.aborted) request.abort(options.signal.reason)
      else options.signal.addEventListener('abort', () => request.abort(options.signal?.reason), { once: true })
    }
    setLoading(true)
    setError('')
    try {
      const result = await panelRequest<T>(url, { ...options, signal: request.signal })
      if (!mounted.current || request.signal.aborted || epoch.current !== runEpoch) return undefined
      setData(result.data)
      setStatus(result.response.status)
      setLoading(false)
      if (!result.response.ok) setError(`Request failed with status ${result.response.status}`)
      return { response: result.response, data: result.data, ok: result.response.ok, status: result.response.status }
    } catch (err) {
      if (!mounted.current || request.signal.aborted || epoch.current !== runEpoch) return undefined
      setLoading(false)
      setError(err instanceof Error && err.message ? err.message : 'Request failed')
      return undefined
    } finally {
      if (controller.current === request) controller.current = undefined
    }
  }, [])

  return { execute, abort, reset, data, status, loading, error }
}

export function useWriteState<TConflict = unknown>(options?: WriteStateOptions) {
  const [engine] = useState(() => createWriteState<TConflict>(options))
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
  const [editor] = useState(() => createCommandEditorState(initial, options))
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
