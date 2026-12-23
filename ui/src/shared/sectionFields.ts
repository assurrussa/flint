import type { EditorValue, Field, FieldChoice, Localized, SectionDescriptor, SectionForm } from './contracts.ts'
import { fieldEntry, translatedControl } from './formRules.ts'
import { sectionLookup } from './inlineSection.ts'
import { localized, localizedError, type Language } from './locale.ts'
import { comparisonValue, relationLabel, type StandaloneSectionState } from './sectionEditor.ts'

/** An explicit field list keeps the original, host-defined input controls. */
export interface SectionFieldSpec {
  key: string
  label: string
  labels?: Localized
  kind?: 'text' | 'textarea' | 'select' | 'checkbox' | 'boolean' | 'date' | 'color' | 'tags' | 'keyvalue'
  type?: string
  options?: readonly FieldChoice[]
  rows?: number
  required?: boolean
  placeholder?: string
}

function isSectionForm(section: SectionDescriptor): section is SectionForm {
  return 'fields' in section && Array.isArray(section.fields)
}

export interface SectionComparison {
  key: string
  locked?: boolean
  label: string
  current: string
  mine: string
}

// A manual editor can omit fields or mask input. Compare only visible scalars,
// never all keys from the response or a serialized object.
function comparable(field: Field | SectionFieldSpec) {
  if ('type' in field && field.type && ![
    'text', 'email', 'number', 'search', 'tel', 'url', 'date', 'datetime-local', 'month', 'week', 'time', 'color',
  ].includes(field.type.toLowerCase())) return false
  if ('read' in field) {
    return field.read && ['text', 'textarea', 'integer', 'boolean', 'select', 'date', 'color'].includes(field.kind)
  }
  return !field.kind || ['text', 'textarea', 'select', 'checkbox', 'boolean', 'date', 'color'].includes(field.kind)
}

function scalar(value: EditorValue | undefined): value is string | number | boolean | null {
  return value === null || typeof value === 'string' || typeof value === 'number' || typeof value === 'boolean'
}

function conflictRows(
  state: StandaloneSectionState, language: Language, fields: readonly (Field | SectionFieldSpec)[], form?: SectionForm,
) {
  if (!state.conflict) return
  const rows: SectionComparison[] = []
  for (const field of fields) {
    if (!comparable(field)) continue
    const key = field.key
    const current = fieldEntry(state.conflict.values, key)
    const mine = fieldEntry(state.values, key)
    if (!scalar(current) || !scalar(mine) || current === mine) continue

    const text = (value: EditorValue, section: SectionDescriptor) => {
      if (fieldEntry(section.relations, key)) return relationLabel(section, key, value, language) ?? '—'
      const options = fieldEntry(form?.choices, key) ?? ('options' in field ? field.options : undefined)
      const choice = options?.find(option => option.value === value)
      return choice ? localized(language, choice.label, choice.labels)
        : comparisonValue(value, language, 'currency' in field ? field.currency : undefined)
    }
    rows.push({
      key, label: localized(language, field.label, field.labels),
      ...(fieldEntry(state.conflict.lockedRatings, key) && { locked: true }),
      current: text(current, state.conflict), mine: text(mine, state.section),
    })
  }
  return rows
}

export function sectionView(state: StandaloneSectionState, language: Language, fields?: readonly SectionFieldSpec[]) {
  const form = !fields && isSectionForm(state.section) ? state.section : undefined
  const visible = fields ?? form?.fields
  if (!visible) throw new Error('SectionEditor needs a SectionForm from flint.EditSections or explicit fields.')

  function error(key: string) {
    const message = fieldEntry(state.errors, key)
    return message && localizedError(language, message, fieldEntry(state.errorCodes, key), fieldEntry(state.errorParams, key))
  }

  // A model validator can reject the whole operation or name a field outside this section.
  const outside = Object.keys(state.errors).find(key => !visible.some(field => field.key === key))
  const generalError = state.stopped ? state.message : outside ? error(outside)
    : state.phase === 'error' && !Object.keys(state.errors).length ? state.message : ''
  return {
    generalError,
    conflict: conflictRows(state, language, visible, form),
    manual: fields?.map(field => ({
      field, value: fieldEntry(state.values, field.key), error: error(field.key),
      label: localized(language, field.label, field.labels),
    })),
    inline: form?.inline ? {
      title: localized(language, form.title ?? '', form.titles),
      section: form, fields: form.fields.map(field => translatedControl(field, state.values)), choices: form.choices,
      dirty: state.dirty, saving: state.saving, busy: state.saving || state.loading,
      conflict: !!state.conflict, stopped: state.stopped, failed: !!generalError,
    } : undefined,
    automatic: form?.fields.map(field => {
      const deps = fieldEntry(form.relations, field.key)
      const changed = deps?.some(key => fieldEntry(state.values, key) !== fieldEntry(form.values, key))
      const options = fieldEntry(form.relationChoices, field.key) ?? fieldEntry(form.choices, field.key)
      return {
        field: translatedControl(field, state.values), value: fieldEntry(state.values, field.key), error: error(field.key),
        disabled: state.stopped || !!fieldEntry(state.conflict?.lockedRatings ?? form.lockedRatings, field.key) ||
          !!deps?.some(key => !fieldEntry(state.values, key)),
        searchUrl: sectionLookup(form, field.key, state.values),
        choices: changed ? [] : options?.map(choice => ({
          ...choice, label: localized(language, choice.label, choice.labels),
        })),
      }
    }),
  }
}
