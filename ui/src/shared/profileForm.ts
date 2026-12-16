import type {
  Localized,
  ProfileField,
  ProfileFieldKind,
  ProfileFormDescriptor,
  ProfileSection,
  ProfileValue,
  ProfileValues,
} from './contracts.ts'
import { localized, translate, type Language } from './locale.ts'
import { panelRequest, type PanelRequestOptions } from './panelRequest.ts'
import { createWriteState, type WritePayload, type WriteReply, type WriteState } from './writeState.ts'

export function effectiveProfileKind(field: Pick<ProfileField, 'kind'>): ProfileFieldKind {
  return field.kind || 'text'
}

export function defaultProfileValue(field: Pick<ProfileField, 'kind'>): ProfileValue {
  return effectiveProfileKind(field) === 'boolean' ? false : ''
}

export function normalizeProfileDraftValue(field: Pick<ProfileField, 'kind'>, raw: unknown): ProfileValue {
  if (effectiveProfileKind(field) === 'boolean') {
    return raw === true
  }
  if (raw === null || raw === undefined) return ''
  return String(raw)
}

export function formatProfileValue(field: ProfileField, value: unknown, language: Language): string {
  const kind = effectiveProfileKind(field)
  if (kind === 'boolean') {
    return value === true ? translate(language, 'Yes') : translate(language, 'No')
  }
  if (value === null || value === undefined || value === '') {
    return '—'
  }
  const text = String(value)
  if (kind === 'select' && field.options?.length) {
    const match = field.options.find(opt => opt.value === text)
    if (match) return localized(language, match.label, match.labels)
  }
  return text
}

export interface ResolvedProfileSection {
  key: string
  title: string
  titles?: Localized
  description?: string
  descriptions?: Localized
  fields: ProfileField[]
}

export function groupProfileFields(
  fields: ProfileField[],
  sections?: ProfileSection[],
  allowedKeys?: ReadonlySet<string>,
): ResolvedProfileSection[] {
  const keep = (f: ProfileField) => !allowedKeys || allowedKeys.has(f.key)
  if (sections && sections.length > 0) {
    const result: ResolvedProfileSection[] = []
    for (const sec of sections) {
      const visible = sec.fields.filter(keep)
      if (visible.length === 0) continue
      result.push({
        key: sec.key,
        title: sec.title,
        titles: sec.titles,
        description: sec.description,
        descriptions: sec.descriptions,
        fields: visible,
      })
    }
    return result
  }
  const visible = fields.filter(keep)
  if (visible.length === 0) return []
  return [{ key: '', title: '', fields: visible }]
}

/**
 * Computes a sparse typed PATCH map from baseline -> draft for editableKeys:
 * - Unchanged keys are omitted.
 * - Booleans emit true/false.
 * - Optional dates cleared to "" emit explicit null.
 * - Text, textarea, and select cleared to "" emit "".
 */
export function diffProfileValues(
  baseline: ProfileValues,
  draft: ProfileValues,
  editableKeys: readonly string[],
  fieldMap: ReadonlyMap<string, ProfileField>,
): ProfileValues {
  const patch: ProfileValues = {}
  for (const key of editableKeys) {
    const field = fieldMap.get(key)
    if (!field) continue
    const kind = effectiveProfileKind(field)
    const orig = normalizeProfileDraftValue(field, baseline[key])
    const next = normalizeProfileDraftValue(field, draft[key])
    if (next === orig) continue
    if (kind === 'boolean') {
      patch[key] = Boolean(next)
    } else if (kind === 'date' && next === '') {
      patch[key] = null
    } else {
      patch[key] = next
    }
  }
  return patch
}

export interface ProfileFormRequestFn {
  <T = unknown>(url: string, options?: PanelRequestOptions): Promise<{
    response: { status: number; headers?: Headers; ok: boolean }
    data?: T
  }>
}

interface ProfilePatchReply extends WritePayload {
  changed?: boolean
  form?: ProfileFormDescriptor
}

export interface ProfileFormState {
  fields: ProfileField[]
  sections?: ProfileSection[]
  baseline: ProfileValues
  draft: ProfileValues
  hasChanges: boolean
  write: WriteState
}

export interface ProfileFormController {
  getState: () => ProfileFormState
  subscribe: (fn: () => void) => () => void
  setField: (key: string, value: ProfileValue) => void
  reset: (form?: ProfileFormDescriptor) => void
  submit: () => Promise<boolean>
  dispose: () => void
}

export function createProfileForm(
  initial: ProfileFormDescriptor,
  options: {
    request?: ProfileFormRequestFn
    notifyOnOutcome?: boolean
    onSaved?: (form: ProfileFormDescriptor) => void
  } = {},
): ProfileFormController {
  const request: ProfileFormRequestFn = options.request ?? panelRequest
  const patchUrl = initial.patchUrl || initial.url
  const engine = createWriteState({
    collectionUrl: patchUrl,
    notifyOnOutcome: options.notifyOnOutcome ?? true,
  })

  let descriptor = initial
  let fieldMap = new Map<string, ProfileField>()
  let editableKeys: string[] = []
  let baseline: ProfileValues = {}
  let draft: ProfileValues = {}

  const listeners = new Set<() => void>()

  function applyDescriptor(next: ProfileFormDescriptor) {
    descriptor = next
    fieldMap = new Map(next.fields.map(f => [f.key, f]))
    editableKeys = next.fields.map(f => f.key)
    const nextBase: ProfileValues = {}
    for (const f of next.fields) {
      nextBase[f.key] = normalizeProfileDraftValue(f, f.value)
    }
    baseline = nextBase
    draft = { ...nextBase }
  }

  applyDescriptor(initial)

  function buildSnapshot(): ProfileFormState {
    const patch = diffProfileValues(baseline, draft, editableKeys, fieldMap)
    return {
      fields: descriptor.fields,
      sections: descriptor.sections,
      baseline,
      draft,
      hasChanges: Object.keys(patch).length > 0,
      write: engine.getState(),
    }
  }

  let snapshot = buildSnapshot()
  function emit() {
    snapshot = buildSnapshot()
    for (const fn of listeners) fn()
  }

  const stopEngine = engine.subscribe(() => emit())

  function setField(key: string, value: ProfileValue) {
    const field = fieldMap.get(key)
    if (!field || engine.getState().busy) return
    draft = { ...draft, [key]: normalizeProfileDraftValue(field, value) }
    const changed = Object.keys(diffProfileValues(baseline, draft, editableKeys, fieldMap)).length > 0
    if (changed) {
      engine.markDirty(key)
    } else {
      engine.markClean()
    }
  }

  function reset(next?: ProfileFormDescriptor) {
    applyDescriptor(next ?? descriptor)
    engine.reset()
    emit()
  }

  async function submit(): Promise<boolean> {
    const values = diffProfileValues(baseline, draft, editableKeys, fieldMap)
    if (Object.keys(values).length === 0) return false
    const outcome = await engine.runWrite<ProfilePatchReply>(
      async signal => {
        const res = await request<ProfilePatchReply>(patchUrl, {
          method: 'PATCH',
          body: { values },
          signal,
        })
        return {
          status: res.response.status,
          headers: res.response.headers,
          data: res.data ?? {},
        } as WriteReply<ProfilePatchReply>
      },
      {
        verify: data => typeof data.changed === 'boolean',
        onSuccess: data => {
          if (data.form) {
            applyDescriptor(data.form)
            options.onSaved?.(data.form)
          } else {
            baseline = { ...draft }
          }
          emit()
        },
      },
    )
    return outcome?.kind === 'ok'
  }

  function dispose() {
    stopEngine()
    engine.abort()
    listeners.clear()
  }

  return {
    getState: () => snapshot,
    subscribe(fn: () => void) {
      listeners.add(fn)
      return () => { listeners.delete(fn) }
    },
    setField,
    reset,
    submit,
    dispose,
  }
}
