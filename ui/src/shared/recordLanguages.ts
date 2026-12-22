import type { Field, ListRecord } from './contracts.ts'
import type { EditorState } from './editor.ts'
import { fieldEntry } from './formRules.ts'
import { translate } from './locale.ts'
import type { FormSection } from './presentation.ts'

// The content language belongs to this editor or list. Changing the interface
// locale must not switch the draft or write the employee's language preference.
export function recordLanguages(fields: Field[], shown?: Field[]) {
  const available = shown && new Set(shown.filter(field => field.read).map(field => field.key))
  const locales = new Set<string>()
  for (const field of fields) {
    if (available && !available.has(field.key)) continue
    if (field.read && field.translationInput) locales.add(field.translationInput.locale)
  }
  return [...locales]
}

export function invalidLanguage(section: FormSection | undefined, state: EditorState) {
  const fields = state.validationSection
    ? section?.groups.find(group => group.saveKey === state.validationSection)?.fields
    : section?.fields
  const first = fields?.find(field => fieldEntry(state.errors, field.key) ||
    fieldEntry(state.errorCodes, field.key) || fieldEntry(state.draft?.problems, field.key))
  return first?.translationInput?.locale
}

// Project into a copy for display only. Keep the row, raw section snapshots,
// edit values and action arguments untouched, even for a missing translation.
export function recordLanguagesView(fields: Field[], selected: string, language: string) {
  const visible = new Map(fields.filter(field => field.read && (!field.hideOnIndex || !field.hideOnDetail))
    .map(field => [field.key, field]))
  const bindings = fields.filter(field => field.read && field.translationInput && visible.has(field.translationInput.source))
  const locales = recordLanguages(bindings)
  const current = locales.includes(selected) ? selected : locales[0]
  const translated = new Map(bindings.filter(field => field.translationInput!.locale === current)
    .map(field => [field.translationInput!.source, field]))
  function display(row: ListRecord, key: string) {
    const target = translated.get(key)
    if (!target) return fieldEntry(row.values, key)
    const text = fieldEntry(row.values, target.key)
    if (typeof text === 'string' && text.trim()) return text
    const input = target.translationInput!
    const fallback = input.fallback && input.fallbackLocale && fieldEntry(row.values, input.fallback)
    return typeof fallback === 'string' && fallback.trim()
      ? fallback + ' · ' + input.fallbackLocale!.toUpperCase()
      : translate(language, 'Translation missing')
  }
  function detail(row: ListRecord | null) {
    if (!row || !translated.size) return row
    const values = { ...row.values }
    for (const key of translated.keys()) {
      if (Object.hasOwn(row.values, key)) values[key] = display(row, key) ?? null
    }
    return { ...row, values }
  }
  function secondary(key: string) {
    return translated.has(key) && translated.get(key)!.key !== key
  }
  return { locales, current, display, detail, secondary }
}
