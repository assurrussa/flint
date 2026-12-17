import type { Field, FormPreview, Values } from './contracts.ts'
import { fieldEntry } from './formRules.ts'
import { localized, translate, type Language } from './locale.ts'

type Suggestions = FormPreview['slugSuggestions']

function suggestion(field: Field, key: string, suggestions?: Suggestions) {
  const value = fieldEntry(fieldEntry(suggestions, field.key), key)
  return typeof value === 'string' ? value : ''
}

// Preview and save share Laravel's spelling. Never manufacture an address from
// the local inputs while an older request is in flight.
export function slugDefaults(fields: Field[], values: Values, edited: Values, suggestions?: Suggestions) {
  const result = { ...values }
  for (const field of fields) {
    if (Object.hasOwn(edited, field.key)) continue
    const value = field.slug?.sources.map(key => suggestion(field, key, suggestions)).find(Boolean)
    if (value) result[field.key] = value
    else delete result[field.key]
  }
  return result
}

export function slugControl(field: Field, fields: Field[], values: Values, language: Language, suggestions?: Suggestions) {
  if (!field.slug) return
  const value = values[field.key]
  const preview = field.slug.prefix && typeof value === 'string' && value ? field.slug.prefix + value : ''
  const choices = field.slug.sources.flatMap(key => {
    const source = fields.find(item => item.key === key)
    if (!source) return []
    const name = localized(language, source.label, source.labels)
    return [{ key, label: translate(language, 'Generate from {source}', { source: name }), value: suggestion(field, key, suggestions) }]
  })
  return { preview, choices }
}

export type SlugControl = ReturnType<typeof slugControl>
