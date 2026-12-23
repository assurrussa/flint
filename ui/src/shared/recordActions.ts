import type { ActionEffect, EditorValue, Field, FieldValue, ListProps, ListRecord, RecordAction, Values } from './contracts.ts'
import { confirmAction, hasConfirmationOverride, notify } from './feedback.ts'
import { applyRules, fieldEntry } from './formRules.ts'
import { icons, type IconName } from './icons.ts'
import { localized, localizedError, translate, type Language, type Parameters } from './locale.ts'

export function fieldBadge(field: Field, value: FieldValue | undefined, language: Language) {
  if (value == null || !field.badges || !Object.hasOwn(field.badges, String(value))) return
  const badge = field.badges[String(value)]
  return { label: localized(language, badge.label, badge.labels), tone: badge.tone, ...(badge.tooltip && { tooltip: translate(language, badge.tooltip) }) }
}

export interface ActionControl {
  action: RecordAction
  label: string
  title: string
  icon?: IconName
  disabled?: string
  url: string
  confirm: boolean
  row?: ListRecord
  records: { id: string; revision: string }[]
  skipped: { id?: string, reason?: string }[]
}

// A partial infinite-scroll response only appends rows. The first permitted
// link for each action in that batch carries its description for later rows.
export function actionCatalog({ gridScroll, recordActions }: Pick<ListProps, 'gridScroll' | 'recordActions'>) {
  if (!gridScroll) return recordActions ?? []
  const catalog = new Map(recordActions?.map(action => [action.key, action]))
  for (const row of gridScroll.data) {
    for (const { key, description } of row.recordActions ?? []) {
      if (description?.key === key) catalog.set(key, description)
    }
  }
  return [...catalog.values()]
}

// Only the per-record capabilities grant a place in the menu or bulk preview.
// Keep the displayed subset and its revisions together until confirmation.
export function recordActionControls(catalog: RecordAction[], target: ListRecord | ListRecord[], language: Language) {
  const row = Array.isArray(target) ? undefined : target
  const rows = Array.isArray(target) ? target : [target]
  const controls: ActionControl[] = []
  for (const action of catalog) {
    if (!row && !action.bulkUrl) continue
    const records: ActionControl['records'] = []
    const skipped: ActionControl['skipped'] = []
    let url = action.bulkUrl
    let disabled = ''
    for (const item of rows) {
      const grant = item.recordActions?.find(grant => grant.key === action.key)
      if (!grant?.url || !item.revision) {
        // Include the omission in the count without disclosing a hidden row.
        skipped.push({})
        continue
      }
      if (row) url = grant.url
      if (grant.disabled) {
        const reason = localized(language, grant.disabled, grant.disabledLabels)
        disabled ||= reason
        skipped.push({ id: item.id, reason })
      } else records.push({ id: item.id, revision: item.revision })
    }
    if (!url || !records.length && !disabled) continue
    const name = localized(language, action.label, action.labels)
    const count = records.length
    const label = row ? name : count === rows.length ? name + ' ' + count
      : translate(language, '{action} {count} of {total}', { action: name, count, total: rows.length })
    const confirm = !row || !!action.confirm || !!action.danger
    controls.push({
      action, label, row, records, skipped, url, confirm,
      title: localized(language, action.confirm ?? (confirm ? translate(language, 'Run this action?') : name), action.confirmLabels),
      icon: action.icon && Object.hasOwn(icons, action.icon) ? action.icon as IconName : undefined,
      disabled: count ? undefined : disabled,
    })
  }
  return controls
}

// A host can explicitly decline or replace Flint's built-in confirmation.
// Form actions already have their own form dialog.
export function confirmWithHost(control: ActionControl, language: Language, trigger?: HTMLElement) {
  if (!control.confirm || control.action.form || !hasConfirmationOverride()) return
  return confirmAction({
    title: control.title, confirmLabel: control.label, cancelLabel: translate(language, 'Cancel'),
    message: control.records.map(({ id }) => '#' + id).join(', '),
    danger: control.action.danger, trigger,
  })
}

export interface ActionValidation {
  errors?: Record<string, string>
  errorCodes?: Record<string, string>
  errorParams?: Record<string, Parameters>
}

export interface ActionDraft extends ActionValidation {
  control: ActionControl
  values: Values
  trigger?: HTMLElement
  validation: number
  previousCount?: number
  message?: string
}

export function newActionDraft(control: ActionControl, trigger?: HTMLElement): ActionDraft {
  const form = control.action.form
  const values = { ...form?.initialValues }
  for (const field of form?.fields ?? []) {
    if (field.kind === 'boolean' && !field.nullable && !Object.hasOwn(values, field.key)) values[field.key] = false
  }
  return { control, values, trigger, validation: 0 }
}

export function changeActionValue(draft: ActionDraft, key: string, value: EditorValue): ActionDraft {
  const values = { ...draft.values, [key]: value }
  const field = draft.control.action.form?.fields.find(field => field.key === key)
  if (value === null && field && !field.nullable && (field.kind === 'integer' || field.kind === 'select')) delete values[key]
  const errors = { ...draft.errors }
  delete errors[key]
  return { ...draft, values, errors, message: '' }
}

export function invalidActionDraft(draft: ActionDraft, data: ActionValidation, message: string): ActionDraft {
  return {
    ...draft, errors: data.errors, errorCodes: data.errorCodes, errorParams: data.errorParams,
    validation: draft.validation + 1, message,
  }
}

// Rebuild from the submitted IDs only, never from the live checkbox selection.
// A revoked or removed grant counts as skipped without exposing its identity.
export function reviewActionDraft(draft: ActionDraft, control?: ActionControl): ActionDraft | undefined {
  if (!control || control.action.key !== draft.control.action.key || control.url !== draft.control.url) return
  const before = new Set(draft.control.records.map(({ id }) => id))
  if (control.records.some(({ id }) => !before.has(id))) return
  const next = newActionDraft(control, draft.trigger)
  const original = new Set(draft.control.action.form?.fields.map(field => field.key))
  for (const { key } of control.action.form?.fields ?? []) {
    if (!original.has(key)) continue
    if (Object.hasOwn(draft.values, key)) next.values[key] = draft.values[key]
    else delete next.values[key] // An explicitly cleared field must stay unset.
  }
  return { ...next, previousCount: before.size, validation: draft.validation + 1 }
}

export function actionSummary(draft: ActionDraft) {
  const { records, skipped } = draft.control
  const limit = 6
  return {
    visible: records.slice(0, limit),
    remaining: records.slice(limit),
    excluded: skipped.filter(item => item.id),
    hidden: skipped.filter(item => !item.id).length,
    total: records.length + skipped.length,
  }
}

function fields({ control, values }: ActionDraft) {
  const form = control.action.form
  if (!form) return []
  return form.fields.map(field => applyRules(form.fields, field, values, 'create', fieldEntry(form.rules, field.key)))
}

function validationMessage(validation: ActionValidation, language: Language, key: string, message: string) {
  return localizedError(language, message, fieldEntry(validation.errorCodes, key), fieldEntry(validation.errorParams, key))
}

// A domain or model error may refer to the entire operation or to a field
// outside this action's form. Surface it in the summary instead of losing it.
export function actionError(validation: ActionValidation, language: Language, draft?: ActionDraft) {
  const errors = Object.entries(validation.errors ?? {}).filter(([, message]) => typeof message === 'string' && message.trim())
  const visible = draft && fields(draft).filter(field => !field.concealed)
  const error = errors.find(([key]) => key === '_form')
    ?? errors.find(([key]) => !visible?.some(field => field.key === key))
  if (!error) return
  const [key, message] = error
  return validationMessage(validation, language, key, message)
}

export function actionChoiceSource(draft: ActionDraft, key: string): string | undefined {
  const form = draft.control.action.form
  if (!form?.choicesUrl || !form.choiceSearch?.includes(key)) return undefined
  const target = new URL(form.choicesUrl, 'https://panel.invalid')
  target.searchParams.set('field', key)
  return target.pathname + target.search
}

export function actionFields(draft: ActionDraft, language: Language) {
  return fields(draft).filter(field => !field.concealed).map(field => {
    const key = field.key
    const error = fieldEntry(draft.errors, key)
    return {
      field,
      value: fieldEntry(draft.values, key),
      choices: fieldEntry(draft.control.action.form?.choices, key)?.map(choice => ({
        ...choice, label: localized(language, choice.label, choice.labels),
      })),
      searchUrl: actionChoiceSource(draft, key),
      error: error && validationMessage(draft, language, key, error),
    }
  })
}

const validEffectTones = new Set<NonNullable<ActionEffect['tone']>>(['success', 'info', 'warning', 'error'])

export function safeSameOriginPath(raw?: string): string | undefined {
  if (!raw || !raw.startsWith('/') || raw.startsWith('//') || /[\u0000-\u001f\u007f\\]/.test(raw)) return undefined
  if (typeof window !== 'undefined' && window.location?.origin) {
    try {
      const parsed = new URL(raw, window.location.origin)
      if (parsed.origin !== window.location.origin) return undefined
      return parsed.pathname + parsed.search + parsed.hash
    } catch {
      return undefined
    }
  }
  return raw
}

export function triggerActionDownload(download: NonNullable<ActionEffect['download']>) {
  if (typeof document === 'undefined') return
  const link = document.createElement('a')
  link.download = download.filename || 'download'
  let objectUrl: string | undefined
  try {
    if (download.dataBase64) {
      const binary = atob(download.dataBase64)
      const bytes = new Uint8Array(binary.length)
      for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i)
      const blob = new Blob([bytes], { type: download.contentType || 'application/octet-stream' })
      objectUrl = URL.createObjectURL(blob)
      link.href = objectUrl
    } else {
      const safeUrl = safeSameOriginPath(download.url)
      if (!safeUrl) return
      link.href = safeUrl
      link.rel = 'noopener'
    }
    link.style.display = 'none'
    document.body.append(link)
    link.click()
    link.remove()
  } catch {
    if (objectUrl) URL.revokeObjectURL(objectUrl)
    return
  }
  if (objectUrl) setTimeout(() => URL.revokeObjectURL(objectUrl!), 60_000)
}

export function applyActionEffect(
  effect: ActionEffect,
  hasServerNotice: boolean,
  navigate?: (url: string) => void,
): { redirected: boolean } {
  try {
    if (effect.download) triggerActionDownload(effect.download)
  } catch {
    // Download failure must not leave action busy state stuck.
  }
  if (!hasServerNotice && effect.notice) {
    const tone = effect.tone && validEffectTones.has(effect.tone) ? effect.tone : 'success'
    notify({
      type: tone,
      message: effect.notice,
      ...(effect.operationId && { operationId: effect.operationId }),
    })
  }
  const safeRedirect = safeSameOriginPath(effect.redirectUrl)
  if (safeRedirect) {
    if (navigate) navigate(safeRedirect)
    else if (typeof window !== 'undefined') window.location.assign(safeRedirect)
    return { redirected: true }
  }
  return { redirected: false }
}

export function actionPayload(control: ActionControl, draft?: ActionDraft) {
  const values = draft && control.action.form && Object.fromEntries(fields(draft)
    .filter(field => !field.inactive && Object.hasOwn(draft.values, field.key))
    .map(({ key }) => [key, draft.values[key]]))
  return {
    ...(control.row ? { revision: control.records[0].revision } : { records: control.records }),
    ...(values && { values }),
    ...(control.confirm && { confirmed: true }),
  }
}
