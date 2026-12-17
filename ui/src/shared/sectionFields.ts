import type { EditorValue, Field, Localized, SectionDescriptor, SectionForm } from './contracts.ts'
import { fieldEntry } from './formRules.ts'
import { localized, localizedError, type Language } from './locale.ts'
import { comparisonValue, type StandaloneSectionState } from './sectionEditor.ts'

/** An explicit field list keeps the original, host-defined input controls. */
export interface SectionFieldSpec {
  key: string
  label: string
  labels?: Localized
  type?: string
  required?: boolean
  placeholder?: string
}

function isSectionForm(section: SectionDescriptor): section is SectionForm {
  return 'fields' in section && Array.isArray(section.fields)
}

export interface SectionComparison {
  key: string
  label: string
  current: string
  mine: string
}

// A manual editor can omit fields or mask input. Compare only visible scalars,
// never all keys from the response or a serialized object.
function comparable(field: Field | SectionFieldSpec) {
  if ('type' in field && field.type && ![
    'text', 'email', 'number', 'search', 'tel', 'url', 'date', 'datetime-local', 'month', 'week', 'time',
  ].includes(field.type.toLowerCase())) return false
  return !('kind' in field) || (field.read && ['text', 'integer', 'boolean', 'select'].includes(field.kind))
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

    const text = (value: EditorValue) => {
      const choice = fieldEntry(form?.choices, key)?.find(option => option.value === value)
      return choice ? localized(language, choice.label, choice.labels)
        : comparisonValue(value, language, 'currency' in field ? field.currency : undefined)
    }
    rows.push({ key, label: localized(language, field.label, field.labels), current: text(current), mine: text(mine) })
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
    automatic: form?.fields.map(field => ({
      field, value: fieldEntry(state.values, field.key), error: error(field.key),
      choices: fieldEntry(form.choices, field.key)?.map(choice => ({
        ...choice, label: localized(language, choice.label, choice.labels),
      })),
    })),
  }
}
