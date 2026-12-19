import type { Router } from '@inertiajs/core'
import type { Field, FieldChoice, FieldValue, ListRecord } from './contracts.ts'
import { mutate } from './editor.ts'
import { notifyServer } from './feedback.ts'
import { currentLocale, localized, localizedError, translate } from './locale.ts'
import { rejectionNotice } from './request.ts'
import { readAfterWrite } from './visit.ts'

export interface InlineProps {
  row: ListRecord
  field: Field
  blocked?: boolean
  choices?: FieldChoice[]
}

export function inlineEnabled({ row, field }: InlineProps) {
  return !!(row.inlineUrl && row.revision && row.inlineValues && Object.hasOwn(row.inlineValues, field.key))
}

// A list reload replaces the row object. Keep the revision from the moment
// editing started, even if another cell's save refreshes this row.
export function inlineDraft({ row, field }: InlineProps) {
  return { id: row.id, url: row.inlineUrl, revision: row.revision, key: field.key, value: String(row.inlineValues?.[field.key] ?? '') }
}

export type InlineDraft = ReturnType<typeof inlineDraft> & { saved?: boolean }

export function sameInlineCell({ row, field }: InlineProps, draft: InlineDraft) {
  return row.id === draft.id && row.inlineUrl === draft.url && field.key === draft.key
}

export function inlineInput({ row, field, choices }: InlineProps) {
  const { language } = currentLocale.getState()
  const value = String(row.inlineValues?.[field.key] ?? '')
  const label = localized(language, field.label, field.labels)
  let options = field.kind === 'boolean' ? [
    { value: 'true', label: translate(language, 'Yes') }, { value: 'false', label: translate(language, 'No') },
  ] : choices
  if (field.kind === 'select' && value && !options?.some(choice => choice.value === value)) {
    options = [...(options ?? []), { value, label: value }]
  }
  return { value, label, options, canClear: field.nullable && !field.required }
}

export function inlineValue(field: Field, value: string): FieldValue {
  if (value === '' && field.kind !== 'text') return null
  if (field.kind === 'boolean') return value === 'true'
  return value
}

export async function saveInline(props: InlineProps, draft: InlineDraft, router: Pick<Router, 'reload'>) {
  const { row, field } = props
  const { language } = currentLocale.getState()
  const failed = translate(language, 'The operation could not be completed.')
  async function refresh() {
    const fresh = await readAfterWrite(options => router.reload(options))
    return fresh ? '' : { saved: true, message: translate(language, 'Saved. Reload the list to see the changes.') }
  }
  if (!inlineEnabled(props) || props.blocked || !sameInlineCell(props, draft)) return failed
  if (draft.saved) return refresh()
  if (draft.revision !== row.revision) return translate(language, 'The record changed. Reload the list.')
  if (draft.value === inlineInput(props).value) return ''
  const source = window.location.href
  try {
    const result = await mutate(row.inlineUrl!, 'PATCH', { [field.key]: inlineValue(field, draft.value) }, draft.revision)
    const { response, data } = result
    if (response.status === 409) return translate(language, 'The record changed. Reload the list.')
    if (response.status === 422) {
      const key = data.errors?.[field.key] ? field.key : Object.keys(data.errors ?? {})[0]
      return key ? localizedError(language, data.errors?.[key], data.errorCodes?.[key], data.errorParams?.[key]) : failed
    }
    if (!response.ok) return rejectionNotice(response.status)?.message ?? failed
    if (!data.location) return failed
    notifyServer(data.notification)
    if (source !== window.location.href) return ''
    return refresh()
  } catch {
    return failed
  }
}
