import type { Field, FieldChoice, SectionDescriptor, SectionForm, Values } from './contracts.ts'
import { fieldEntry } from './formRules.ts'
import { display } from './list.ts'
import { localized, type Language } from './locale.ts'
import { panelRequest } from './panelRequest.ts'
import type { ChoiceSource } from './choiceSearch.ts'

export interface InlineProps {
  title: string
  section: SectionDescriptor
  fields: Field[]
  choices?: Record<string, FieldChoice[]>
  dirty: boolean
  busy: boolean
  saving: boolean
  conflict: boolean
  stopped?: boolean
  failed?: boolean
}

export function inlineSummary(props: InlineProps, language: Language) {
  const { fields, section } = props
  const single = fields.length === 1 ? fields[0] : undefined
  const rating = single?.rating && {
    ...single.rating, label: props.title,
    value: String(fieldEntry(section.values, single.key) ?? ''),
    disabled: props.busy || props.stopped || ('inactive' in single && !!single.inactive) || !!fieldEntry(section.lockedRatings, single.key),
  }
  const text = fields.map(field => {
    const value = fieldEntry(section.values, field.key)
    const choices = fieldEntry(section.relationChoices, field.key) ?? fieldEntry(props.choices, field.key)
    const choice = choices?.find(item => item.value === value)
    if (choice) return localized(language, choice.label, choice.labels)
    if (fieldEntry(section.relations, field.key)) return ''
    return value == null || value === '' ? '' : display(value, language, field.currency)
  }).filter(Boolean).join(' ')
  return { rating, tooltip: section.tooltip || single?.tooltip, text: text || '—' }
}

// Keep the lookup identity stable while typing. A change to a parent or a
// newly saved baseline invalidates the old suggestions in both frameworks.
const searches = new WeakMap<SectionForm, Map<string, { context: string, source: ChoiceSource }>>()

export function sectionLookup(form: SectionForm, key: string, values: Values) {
  const drivers = fieldEntry(form.relations, key)
  const url = form.searchUrl
  if (!drivers || !url) return
  const parents = Object.fromEntries(drivers.map(name => [name, fieldEntry(values, name)]))
  const context = JSON.stringify(parents)
  const cache = searches.get(form) ?? new Map<string, { context: string, source: ChoiceSource }>()
  searches.set(form, cache)
  const prior = cache.get(key)
  if (prior?.context === context) return prior.source
  const source: ChoiceSource = async (term, signal) => {
    const { response, data } = await panelRequest<{ choices?: FieldChoice[] }>(url, {
      method: 'POST', signal, body: { field: key, term, values: parents, snapshot: form.snapshot },
    })
    if (!response.ok) throw new Error('Could not load section choices')
    return data?.choices ?? []
  }
  cache.set(key, { context, source })
  return source
}

export function inlineKey(event: KeyboardEvent, cancel: () => void, save: () => void) {
  if (event.defaultPrevented || event.isComposing) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    cancel()
  } else if (event.key === 'Enter' && event.target instanceof HTMLInputElement) {
    event.preventDefault()
    save()
  }
}
