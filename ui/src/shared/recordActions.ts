import type { Field, FieldValue, ListProps, ListRecord, RecordAction, Values } from './contracts.ts'
import { applyRules, fieldEntry } from './formRules.ts'
import { icons, type IconName } from './icons.ts'
import { localized, localizedError, translate, type Language, type Parameters } from './locale.ts'

export function fieldBadge(field: Field, value: FieldValue | undefined, language: Language) {
  if (value == null || !field.badges || !Object.hasOwn(field.badges, String(value))) return
  const badge = field.badges[String(value)]
  return { label: localized(language, badge.label, badge.labels), tone: badge.tone }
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
    let url = action.bulkUrl
    let disabled = ''
    for (const item of rows) {
      const grant = item.recordActions?.find(grant => grant.key === action.key)
      if (!grant?.url || !item.revision) continue
      if (row) url = grant.url
      if (grant.disabled) disabled ||= localized(language, grant.disabled, grant.disabledLabels)
      else records.push({ id: item.id, revision: item.revision })
    }
    if (!url || !records.length && !disabled) continue
    const name = localized(language, action.label, action.labels)
    const count = records.length
    const label = row ? name : count === rows.length ? name + ' ' + count
      : translate(language, '{action} {count} of {total}', { action: name, count, total: rows.length })
    const confirm = !row || !!action.confirm || !!action.danger
    controls.push({
      action, label, row, records, url, confirm,
      title: localized(language, action.confirm ?? (confirm ? translate(language, 'Run this action?') : name), action.confirmLabels),
      icon: action.icon && Object.hasOwn(icons, action.icon) ? action.icon as IconName : undefined,
      disabled: count ? undefined : disabled,
    })
  }
  return controls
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
  message?: string
}

function fields({ control, values }: ActionDraft) {
  const form = control.action.form!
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
      error: error && validationMessage(draft, language, key, error),
    }
  })
}

export function actionPayload(control: ActionControl, draft?: ActionDraft) {
  const values = draft && Object.fromEntries(fields(draft)
    .filter(field => !field.inactive && Object.hasOwn(draft.values, field.key))
    .map(({ key }) => [key, draft.values[key]]))
  return {
    ...(control.row ? { revision: control.records[0].revision } : { records: control.records }),
    ...(values && { values }),
    ...(control.confirm && { confirmed: true }),
  }
}
