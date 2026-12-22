import type { EditorValue, Field, SectionDescriptor, SectionResult, SectionState, Values } from './contracts.ts'
import { completeValues, draftCopy, sameDraftValue } from './draftValues.ts'
import type { EditorState } from './editor.ts'
import { fieldEntry } from './formRules.ts'
import { display } from './list.ts'
import { localized, localizedError, type Language, type Parameters } from './locale.ts'
import { panelRequest } from './panelRequest.ts'
import { createWriteState, type WritePhase, type WriteReply } from './writeState.ts'

interface Notice {
  message: string
  code?: string
  params?: Parameters
  error?: boolean
}

export interface SectionDraft {
  base: SectionState
  conflicts: Map<string, SectionDescriptor>
  notices: Map<string, Notice>
  pending?: string
  stale?: boolean
  stopped?: string
}

export function sectionDraft(base: SectionState): SectionDraft {
  return { base, conflicts: new Map(), notices: new Map() }
}

export function wholeFormBlocked(state: EditorState) {
  const draft = state.section
  return state.busy || !!(draft?.pending || draft?.stale || draft?.conflicts.size || draft?.stopped)
}

export function sectionChanges(section: SectionDescriptor, changed: Values) {
  return Object.fromEntries(Object.entries(changed).filter(([key]) => Object.hasOwn(section.values, key)))
}

export function comparisonValue(value: EditorValue, language: Language, currency?: string) {
  // A nullable text field can hold both an empty string and null. Quote
  // blank and placeholder-like strings so the two alternatives stay distinct.
  if (typeof value === 'string' && (!value.trim() || value === '—' || value.startsWith('"'))) return JSON.stringify(value)
  return display(value, language, currency)
}

export function relationLabel(section: SectionDescriptor, key: string, value: EditorValue, language: Language) {
  if (!fieldEntry(section.relations, key)) return
  const choice = fieldEntry(section.relationChoices, key)?.find(option => option.value === value)
  return choice ? localized(language, choice.label, choice.labels) : undefined
}

export function sectionControls(state: EditorState, key: string, fields: Field[], language: Language) {
  const draft = state.section
  const section = fieldEntry(draft?.base.sections, key)
  if (!draft || !section || draft.stopped) return
  const notice = draft.notices.get(key)
  const conflict = draft.conflicts.get(key)
  return {
    key,
    section,
    busy: state.busy || !!draft.pending,
    saving: draft.pending === key,
    dirty: Object.keys(sectionChanges(section, state.changed)).length > 0,
    conflict: conflict && fields.map(field => ({
      key: field.key, label: localized(language, field.label, field.labels),
      ...(fieldEntry(conflict.lockedRatings, field.key) && { locked: true }),
      current: fieldEntry(conflict.relations, field.key)
        ? relationLabel(conflict, field.key, conflict.values[field.key], language) ?? '—'
        : comparisonValue(conflict.values[field.key], language, field.currency),
      mine: fieldEntry(section.relations, field.key)
        ? relationLabel(section, field.key, state.values[field.key], language)
          ?? relationLabel({ ...section, relationChoices: state.draft?.choices }, field.key, state.values[field.key], language) ?? '—'
        : comparisonValue(state.values[field.key], language, field.currency),
    })),
    error: notice?.error,
    ssoUnavailable: notice?.code === 'sso_unavailable',
    message: notice && localizedError(language, notice.message, notice.code, notice.params),
  }
}

// A validation problem on a different tab belongs to that draft. A host
// validation error outside this patch is shown as a section-level message.
export function sectionErrors(state: EditorState, section: SectionDescriptor, result?: SectionResult) {
  function replace<T>(before: Record<string, T>, incoming?: Record<string, T>) {
    const next = { ...before }
    for (const key of Object.keys(section.values)) {
      if (incoming && Object.hasOwn(incoming, key)) next[key] = incoming[key]
      else delete next[key]
    }
    return next
  }
  const errors = replace(state.errors, result?.errors)
  const checked = state.code === 'check_fields' && !Object.keys(errors).length && !Object.keys(state.draft?.problems ?? {}).length
  return {
    errors, errorCodes: replace(state.errorCodes, result?.errorCodes),
    errorParams: replace(state.errorParams, result?.errorParams),
    ...(checked && { message: '', code: undefined }),
  }
}

export function sectionProblem(section: SectionDescriptor, result: SectionResult): Notice {
  const key = Object.keys(result.errors ?? {}).find(k => !Object.hasOwn(section.values, k))
  return key
    ? { error: true, message: result.errors![key], code: result.errorCodes?.[key], params: result.errorParams?.[key] }
    : { error: true, message: result.message || 'Check the submitted fields.', code: result.code }
}

// Each reply must describe the same editor. Never adopt a new record revision
// while a field or a whole group is missing from the response.
export function completeSections(previous: SectionState, next: SectionState) {
  if (!next?.remainderSnapshot || !next.sections ||
      Object.keys(previous.sections).length !== Object.keys(next.sections).length ||
      (previous.revision && !next.revision) || (previous.snapshot && !next.snapshot)) return false
  return Object.values(previous.sections).every(section => {
    const fresh = fieldEntry(next.sections, section.key)
    return fresh?.key === section.key && fresh.saveUrl === section.saveUrl && fresh.snapshot && fresh.values &&
      Object.keys(section.values).length === Object.keys(fresh.values).length &&
      Object.keys(section.values).every(field => Object.hasOwn(fresh.values, field))
  })
}

// Compare stored values against the original base, including local edits that
// are inactive under the current form rules. A change made during the request
// counts even if the user typed the original value again.
export function reconcileSections(
  draft: SectionDraft, fresh: SectionState, requested: string, submitted: Values | undefined,
  initial: Values, edited: Values, touched: Set<string>,
) {
  const notices = new Map(draft.notices)
  const conflicts = new Map(draft.conflicts)
  const sections = { ...draft.base.sections }
  for (const section of Object.values(draft.base.sections)) {
    const key = section.key
    const current = fresh.sections[key]
    const target = key === requested
    const fields = Object.keys(section.values)
    if (!conflicts.has(key)) {
      for (const k of fields) {
        // Before a conflict, a previously undone edit is clean. During a
        // request or an open conflict the same input may be intentional.
        if (!touched.has(k) && Object.is(initial[k], edited[k])) delete edited[k]
      }
    }
    const dirty = fields.some(k => Object.hasOwn(edited, k))
    const conflicting = target ? !submitted : conflicts.has(key) || dirty && section.snapshot !== current.snapshot
    if (conflicting) {
      // Keep the old token until the user explicitly resolves this conflict.
      conflicts.set(key, current)
      notices.delete(key)
      continue
    }
    sections[key] = current
    if (section.snapshot !== current.snapshot) notices.delete(key)
    for (const k of fields) {
      if (target && submitted && Object.hasOwn(submitted, k) && !touched.has(k)) delete edited[k]
      initial[k] = current.values[k]
    }
    if (target && !fields.some(k => touched.has(k))) notices.set(key, { message: 'Section saved.' })
  }
  const stale = draft.stale || draft.base.remainderSnapshot !== fresh.remainderSnapshot
  return { base: { ...fresh, sections }, stale, conflicts, notices }
}

export function resolveSectionConflict(draft: SectionDraft, current: SectionDescriptor, keep: boolean, initial: Values, edited: Values) {
  const key = current.key
  const conflicts = new Map(draft.conflicts)
  conflicts.delete(key)
  const notices = new Map(draft.notices)
  for (const [field, value] of Object.entries(current.values)) {
    if (!keep || fieldEntry(current.lockedRatings, field) || Object.is(value, edited[field])) delete edited[field]
    initial[field] = value
  }
  if (Object.keys(current.values).some(field => Object.hasOwn(edited, field))) {
    notices.set(key, { message: 'Your changes are still a draft. Save again to apply them.' })
  }
  const base = { ...draft.base, sections: { ...draft.base.sections, [key]: current } }
  return { base, stale: draft.stale, conflicts, notices }
}

export interface StandaloneSectionState {
  section: SectionDescriptor
  values: Values
  phase: WritePhase
  dirty: boolean
  loading: boolean
  saving: boolean
  stopped: boolean
  canSave: boolean
  conflict?: SectionDescriptor
  errors: Record<string, string>
  errorCodes: Record<string, string>
  errorParams: Record<string, Parameters>
  message: string
  validation: number
}

export interface SectionRequest {
  readonly key: string
  readonly targetKey?: string
  readonly version: string
  readonly values: Readonly<Values>
  readonly changes: Readonly<Values>
  readonly signal: AbortSignal
}

export interface SectionResponse extends SectionResult {
  targetKey?: string
  values?: Values
  version?: string
}

export interface StandaloneSectionOptions {
  load?: (request: SectionRequest) => Promise<WriteReply<SectionResponse>>
  save?: (request: SectionRequest) => Promise<WriteReply<SectionResponse>>
  onSaved?: (section: SectionDescriptor, result: SectionResult) => void
  /** The confirmed server values after resolving a conflict, excluding any retained draft. */
  onRebased?: (section: SectionDescriptor) => void
  stoppedMessage?: string
}

function copySection(section: SectionDescriptor) {
  return Object.freeze({ ...section, values: draftCopy(section.values) })
}

// A new version of this record must not evict an unsaved draft.
export function sectionIdentity({ key, saveUrl, targetKey }: SectionDescriptor) {
  return JSON.stringify([key, saveUrl, targetKey])
}

export function createSectionEditorState(initial: SectionDescriptor, options: StandaloneSectionOptions = {}) {
  const engine = createWriteState<SectionDescriptor>({ notifyOnOutcome: false })
  const listeners = new Set<() => void>()
  let section = copySection(initial)
  let values: Values = section.values
  // Preserve a deliberate return to the original value during a request or conflict.
  const editedDuringRequest = new Set<string>()
  let stopped = false
  let stopMessage = ''
  let snapshot = buildSnapshot()
  engine.subscribe(publish)

  function isDirty() {
    return Object.keys(section.values).some(key => !sameDraftValue(section.values[key], values[key]))
  }

  function buildSnapshot(): StandaloneSectionState {
    const write = engine.getState()
    const dirty = !!write.conflict || isDirty()
    const isStopped = stopped || write.stopped
    return {
      section,
      values,
      phase: isStopped ? 'unknown' : write.phase,
      dirty,
      loading: write.phase === 'previewing',
      saving: write.phase === 'saving',
      stopped: isStopped,
      canSave: !write.busy && !isStopped && !write.conflict && dirty,
      conflict: write.conflict,
      errors: write.errors,
      errorCodes: write.errorCodes,
      errorParams: write.errorParams,
      message: stopMessage || write.message,
      validation: write.validation,
    }
  }

  function publish() {
    snapshot = buildSnapshot()
    for (const fn of listeners) fn()
  }

  function setValue(key: string, value: EditorValue) {
    if (stopped || engine.getState().stopped || !Object.hasOwn(section.values, key)) return
    if (engine.getState().busy || engine.getState().conflict) editedDuringRequest.add(key)
    const next = { ...values, [key]: draftCopy(value) }
    if (values[key] !== value) {
      for (const [dep, drivers] of Object.entries(section.relations ?? {})) {
        if (drivers.includes(key)) {
          next[dep] = null
          if (engine.getState().busy || engine.getState().conflict) editedDuringRequest.add(dep)
          engine.clearError(dep)
        }
      }
    }
    values = Object.freeze(next)
    stopMessage = ''
    if (engine.getState().busy || engine.getState().conflict || isDirty()) engine.markDirty(key)
    else engine.markClean()
  }

  async function request(loading: boolean) {
    const state = engine.getState()
    if (stopped || state.busy || state.stopped || state.conflict) return
    const transport = loading ? options.load : options.save
    if (loading && (!transport || isDirty())) return
    if (state.phase === 'unknown') engine.acknowledge()
    const changed = sectionChanges(section, Object.fromEntries(
      Object.entries(values).filter(([key, value]) => !sameDraftValue(section.values[key], value)),
    ))
    if (!loading && !Object.keys(changed).length) return
    const submitted = section
    const submittedValues = values
    function current(data: SectionResponse) {
      const next = transport
        ? { ...submitted, values: data.values, snapshot: data.version }
        : data.sectionState?.sections?.[submitted.key]
      if ((data.key !== undefined && data.key !== submitted.key) ||
          (data.targetKey !== undefined && data.targetKey !== submitted.targetKey) ||
          next?.key !== submitted.key || next.saveUrl !== submitted.saveUrl ||
          (next.targetKey !== undefined && next.targetKey !== submitted.targetKey) ||
          typeof next.snapshot !== 'string' || !next.snapshot.trim() ||
          !completeValues(submitted.values, next.values)) return
      const { lockedRatings: _locks, relationChoices: _choices, ...definition } = submitted
      return copySection({ ...definition, snapshot: next.snapshot, values: next.values,
        ...(next.lockedRatings && { lockedRatings: next.lockedRatings }),
        ...(next.relationChoices && { relationChoices: next.relationChoices }) })
    }

    const run = loading ? engine.runPreview : engine.runWrite
    editedDuringRequest.clear()
    const outcome = await run<SectionResponse>(
      async signal => {
        if (transport) return transport({
          key: submitted.key, values: submittedValues, changes: Object.freeze(changed),
          ...(submitted.targetKey !== undefined && { targetKey: submitted.targetKey }),
          version: submitted.snapshot, signal,
        })
        const { response, data } = await panelRequest<SectionResult>(submitted.saveUrl, {
          method: 'PATCH',
          signal,
          body: { snapshot: submitted.snapshot, values: changed },
        })
        return { status: response.status, headers: response.headers, data }
      },
      {
        notifySuccess: false,
        verify: data => !!current(data),
        extractConflict: current,
        onSuccess: (data, staleEdit) => {
          const latest = current(data)!
          section = latest
          if (!staleEdit) values = latest.values
          else {
            const nextValues = { ...latest.values }
            for (const key of Object.keys(values)) {
              if (!sameDraftValue(submittedValues[key], values[key])) nextValues[key] = values[key]
            }
            values = Object.freeze(nextValues)
          }
          if (!loading) options.onSaved?.(latest, data)
        },
        onConflict: conflict => {
          if (!conflict) {
            stopped = true
            stopMessage = options.stoppedMessage ?? 'Reopen the record to edit the latest version.'
          }
        },
        onValidation: data => {
          if (data.errorCodes?._form === 'invalid_snapshot') {
            stopped = true
            stopMessage = options.stoppedMessage ?? 'Reopen the record before saving.'
          }
        },
        onDenied: () => {
          stopped = true
          stopMessage = options.stoppedMessage ?? 'Reopen the record to edit the latest version.'
        },
        onUnknown: () => {
          if (loading) return
          stopped = true
          stopMessage = options.stoppedMessage ?? 'Reopen the record to edit the latest version.'
        },
      },
    )
    // The transport may have committed even if navigation invalidated its reply.
    if (!loading && !outcome && submitted === section) {
      stopped = true
      stopMessage = options.stoppedMessage ?? 'Reopen the record to edit the latest version.'
    }
    publish()
  }

  function resolveConflict(keepDraft: boolean) {
    const conflict = engine.getState().conflict
    if (!conflict) return
    const rebased = { ...conflict.values }
    if (keepDraft) {
      for (const key of Object.keys(values)) {
        if (fieldEntry(conflict.lockedRatings, key)) continue
        if (editedDuringRequest.has(key) || !sameDraftValue(section.values[key], values[key])) rebased[key] = values[key]
      }
    }
    editedDuringRequest.clear()
    section = conflict
    values = Object.freeze(rebased)
    engine.resolveConflict(keepDraft && isDirty(), () => {
      stopMessage = ''
    })
    publish()
    options.onRebased?.(conflict)
  }

  function sync(next: SectionDescriptor) {
    editedDuringRequest.clear()
    section = copySection(next)
    values = section.values
    stopped = false
    stopMessage = ''
    engine.reset()
    publish()
  }

  return {
    getState: () => snapshot,
    setValue,
    save: () => request(false),
    load: () => request(true),
    resolveConflict,
    sync,
    subscribe(fn: () => void) {
      listeners.add(fn)
      return () => {
        listeners.delete(fn)
        if (!listeners.size) engine.abort()
      }
    },
  }
}
