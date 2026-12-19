// A controlled form. The host owns values, validation, submission and navigation.
export interface FormField {
  key: string
  label: string
  kind: 'text' | 'textarea' | 'select' | 'checkbox'
  inputType?: 'email' | 'number' | 'date' | 'time'
  hint?: string
  readOnly?: boolean
  choices?: readonly { value: string; label: string }[]
}

export type FormValue = string | boolean
export type FormValues = Record<string, FormValue>

export interface FormProps {
  fields: readonly FormField[]
  values: Readonly<FormValues>
  errors?: Readonly<Record<string, string>>
  disabled?: boolean
}

export function formControls({ fields, values, errors, disabled }: FormProps, prefix: string) {
  return fields.map((field, index) => {
    const id = `${prefix}-field-${index}`
    const error = errors && Object.hasOwn(errors, field.key) ? errors[field.key] : undefined
    const value = Object.hasOwn(values, field.key) ? values[field.key] : undefined
    const options = field.choices ?? []
    const native = field.kind === 'text' && field.inputType
    const inputType = native && ['email', 'number', 'date', 'time'].includes(native) ? native : 'text'
    const step = inputType === 'number' ? 'any' : inputType === 'time' ? 1 : undefined
    const description = [field.hint && id + '-hint', error && id + '-error'].filter(Boolean).join(' ')
    const choice = field.kind === 'select' || field.kind === 'checkbox'
    return {
      ...field, id, error, inputType, step, value: typeof value === 'string' ? value : '', checked: value === true,
      options, blank: field.kind === 'select' && !options.some(choice => choice.value === ''),
      // A retired option can still be the stored value. Keep it visible until the user chooses a replacement.
      unavailable: field.kind === 'select' && typeof value === 'string' && value !== '' && !options.some(choice => choice.value === value),
      attrs: {
        id, name: field.key, disabled: disabled || (choice && field.readOnly) || undefined,
        'aria-invalid': error ? true : undefined,
        'aria-describedby': description || undefined,
      },
    }
  })
}
