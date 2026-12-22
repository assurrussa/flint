// A controlled form. The host owns values, validation, submission and navigation.
import { textLimit, type TextOptions } from './length.ts'

export interface FormField extends TextOptions {
  key: string
  label: string
  kind: 'text' | 'textarea' | 'select' | 'checkbox'
  choiceMode?: 'local' | 'list' | 'remote'
  searchUrl?: string
  maxItems?: number
  tagCreate?: { field: string, mode: 'save' | 'enter' | 'temporary', url?: string, draft?: string }
  inputType?: 'email' | 'number' | 'date' | 'time' | 'datetime-local' | 'color'
  hint?: string
  readOnly?: boolean
  choices?: readonly { value: string; label: string }[]
}

export type FormValue = string | boolean
export type FormValues = Record<string, FormValue>

export interface SelectionField extends Omit<FormField, 'kind'> {
  kind: FormField['kind'] | 'multiselect' | 'tags' | 'keyvalue'
}
export type SelectionValues = Record<string, FormValue | string[] | Record<string, string>>

export interface FormProps {
  fields: readonly FormField[]
  values: Readonly<FormValues>
  errors?: Readonly<Record<string, string>>
  disabled?: boolean
  translateLimit?: (message: string) => string
}

// The scalar SDK types stay closed for existing exhaustive consumers.
export interface SelectionFormProps extends Omit<FormProps, 'fields' | 'values'> {
  fields: readonly SelectionField[]
  values: Readonly<SelectionValues>
}

export function formControls({ fields, values, errors, disabled, translateLimit }: SelectionFormProps, prefix: string, rejected?: string) {
  return fields.map((field, index) => {
    const id = `${prefix}-field-${index}`
    const error = errors && Object.hasOwn(errors, field.key) ? errors[field.key] : undefined
    const value = Object.hasOwn(values, field.key) ? values[field.key] : undefined
    const options = field.choices ?? []
    const native = field.kind === 'text' && field.inputType
    const inputType = native && ['email', 'number', 'date', 'time', 'datetime-local', 'color'].includes(native) ? native : 'text'
    const step = inputType === 'number' ? 'any' : inputType === 'time' ? 1 : undefined
    const limit = textLimit(field, value, rejected === field.key, translateLimit)
    const description = [field.tooltip && id + '-tip', limit?.visible && id + '-limit', field.hint && id + '-hint', error && id + '-error'].filter(Boolean).join(' ')
    const choice = field.kind === 'select' || field.kind === 'checkbox' || field.kind === 'multiselect'
    const entries = field.kind === 'keyvalue' && value && typeof value === 'object' && !Array.isArray(value)
      ? Object.entries(value as Record<string, string>).map(([k, v]) => ({ key: k, value: String(v ?? '') }))
      : []
    return {
      selected: Array.isArray(value) ? value : [],
      entries,
      ...field, id, limit, error, inputType, step, value: typeof value === 'string' ? value : '', checked: value === true,
      options, blank: field.kind === 'select' && !options.some(choice => choice.value === ''),
      // A retired option can still be the stored value. Keep it visible until the user chooses a replacement.
      unavailable: field.kind === 'select' && typeof value === 'string' && value !== '' && !options.some(choice => choice.value === value),
      attrs: {
        id, name: field.key, placeholder: field.placeholder, disabled: disabled || (choice && field.readOnly) || undefined,
        'aria-invalid': error || limit?.over ? true : undefined,
        'aria-describedby': description || undefined,
      },
    }
  })
}
