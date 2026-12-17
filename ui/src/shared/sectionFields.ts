import type { Localized, SectionDescriptor, SectionForm } from './contracts.ts'
import { fieldEntry } from './formRules.ts'
import { localized, localizedError, type Language } from './locale.ts'
import type { StandaloneSectionState } from './sectionEditor.ts'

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
