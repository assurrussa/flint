import type { EditorValue, Field, SectionDescriptor, SectionResult, SectionState, Values } from './contracts.ts'
import type { EditorState } from './editor.ts'
import { fieldEntry } from './formRules.ts'
import { display } from './list.ts'
import { localized, localizedError, type Language, type Parameters } from './locale.ts'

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

function comparisonValue(value: EditorValue, language: Language, currency?: string) {
  // A nullable text field can hold both an empty string and null. Quote
  // blank and placeholder-like strings so the two alternatives stay distinct.
  if (typeof value === 'string' && (!value.trim() || value === '—' || value.startsWith('"'))) return JSON.stringify(value)
  return display(value, language, currency)
}

export function sectionControls(state: EditorState, key: string, fields: Field[], language: Language) {
  const draft = state.section
  const section = fieldEntry(draft?.base.sections, key)
  if (!draft || !section || draft.stopped) return
  const notice = draft.notices.get(key)
  const conflict = draft.conflicts.get(key)
  return {
    key,
    busy: state.busy || !!draft.pending,
    saving: draft.pending === key,
    dirty: Object.keys(sectionChanges(section, state.changed)).length > 0,
    conflict: conflict && fields.map(field => ({
      key: field.key, label: localized(language, field.label, field.labels),
      current: comparisonValue(conflict.values[field.key], language, field.currency),
      mine: comparisonValue(state.values[field.key], language, field.currency),
    })),
    error: notice?.error,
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
    if (!keep || Object.is(value, edited[field])) delete edited[field]
    initial[field] = value
  }
  if (Object.keys(current.values).some(field => Object.hasOwn(edited, field))) {
    notices.set(key, { message: 'Your changes are still a draft. Save again to apply them.' })
  }
  const base = { ...draft.base, sections: { ...draft.base.sections, [key]: current } }
  return { base, stale: draft.stale, conflicts, notices }
}
