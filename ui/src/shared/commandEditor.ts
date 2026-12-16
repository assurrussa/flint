import type { EditorValue, Values } from './contracts.ts'
import { draftCopy, sameDraftValue } from './draftValues.ts'
import { createWriteState, type WritePayload, type WriteReply } from './writeState.ts'

export interface CommandPreviewRequest {
  readonly values: Readonly<Values>
  readonly signal: AbortSignal
}

export interface CommandApplyRequest extends CommandPreviewRequest {
  readonly version: string
  readonly requestId: string
}

export interface CommandConfirmation {
  version: string
  summary: string
}

export interface CommandEditorOptions {
  preview(request: CommandPreviewRequest): Promise<WriteReply<WritePayload & Partial<CommandConfirmation>>>
  apply(request: CommandApplyRequest): Promise<WriteReply<WritePayload & { applied?: boolean }>>
  /** Only enable if the server deduplicates by requestId and checks the original payload. */
  idempotent?: boolean
}

export function createCommandEditorState(initial: Values, options: CommandEditorOptions) {
  // Keep the transport and retry policy tied to this editor's target.
  const { preview: requestPreview, apply: requestApply, idempotent } = options
  const engine = createWriteState({ notifyOnOutcome: false })
  const listeners = new Set<() => void>()
  let base = draftCopy(initial)
  let values = base
  let confirmation: CommandConfirmation | undefined
  let applied = false
  let pending: Omit<CommandApplyRequest, 'signal'> | undefined
  let snapshot = read()

  function read() {
    const { phase, busy, errors, message, denied } = engine.getState()
    // A failed preview has no side effects. A lost apply or rejected replay
    // must keep the original immutable request locked until it is confirmed.
    const locked = !!pending
    const uncertain = locked && !busy
    const previewFailed = !locked && phase === 'unknown'
    return {
      values, busy, errors, denied, confirmation, applied, locked,
      phase: uncertain ? 'unknown' as const : previewFailed ? 'error' as const : phase,
      message: uncertain ? 'The result could not be confirmed. Check the record before retrying.'
        : previewFailed ? 'Could not update the preview.'
        : phase === 'conflict' && !message ? 'The data changed. Preview the change again.' : message,
      dirty: locked || !!confirmation || !sameDraftValue(base, values),
      canPreview: !locked && !busy && !confirmation,
      canRetry: uncertain && idempotent === true,
    }
  }

  function publish() {
    snapshot = read()
    for (const listener of listeners) listener()
  }

  function setValue(key: string, value: EditorValue) {
    if (pending || !Object.hasOwn(values, key)) return
    confirmation = undefined
    applied = false
    values = Object.freeze({ ...values, [key]: draftCopy(value) })
    if (engine.getState().phase === 'previewing') engine.abort()
    if (engine.getState().phase === 'unknown') engine.acknowledge()
    engine.markDirty(key)
    publish()
  }

  async function preview() {
    if (!snapshot.canPreview) return
    if (engine.getState().phase === 'unknown') engine.acknowledge()
    confirmation = undefined
    applied = false
    const submitted = values
    const result = engine.runPreview(signal => requestPreview({ values: submitted, signal }), {
      verify: data => typeof data.version === 'string' && !!data.version.trim() &&
        typeof data.summary === 'string' && !!data.summary.trim(),
      onSuccess: data => {
        confirmation = Object.freeze({ version: data.version!, summary: data.summary! })
      },
    })
    publish()
    await result
    publish()
  }

  async function apply(body: Omit<CommandApplyRequest, 'signal'>) {
    const replay = !!pending
    pending = body
    confirmation = undefined
    const result = engine.runWrite(signal => requestApply(Object.freeze({ ...body, signal })), {
      verify: data => data.applied === true,
      onSuccess: () => {
        applied = true
        base = values
      },
    })
    publish()
    const outcome = await result
    // A rejected replay says nothing about the result of the original request.
    if (outcome?.kind === 'ok' || (!replay && outcome && outcome.kind !== 'unknown')) pending = undefined
    publish()
  }

  function confirm() {
    if (!confirmation || pending || engine.getState().busy) return
    const requestId = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
    return apply({ values, version: confirmation.version, requestId })
  }

  function retry() {
    if (!pending || !snapshot.canRetry || engine.getState().busy) return
    engine.acknowledge()
    return apply(pending)
  }

  function reset(next: Values = base) {
    if (pending) return
    engine.reset()
    confirmation = undefined
    applied = false
    base = values = draftCopy(next)
    publish()
  }

  return {
    getState: () => snapshot,
    setValue, preview, confirm, retry, reset,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => {
        listeners.delete(listener)
        if (!listeners.size && engine.getState().busy) {
          engine.abort()
          publish()
        }
      }
    },
  }
}

export type CommandEditorState = ReturnType<ReturnType<typeof createCommandEditorState>['getState']>
