// A controlled form. The host owns values, validation, submission and navigation.
export interface FormField {
  key: string
  label: string
  kind: 'text' | 'textarea' | 'select' | 'checkbox'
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
    return {
      ...field, id, error, value: typeof value === 'string' ? value : '', checked: value === true,
      options, blank: field.kind === 'select' && !options.some(choice => choice.value === ''),
      // A retired option can still be the stored value. Keep it visible until the user chooses a replacement.
      unavailable: field.kind === 'select' && typeof value === 'string' && value !== '' && !options.some(choice => choice.value === value),
      attrs: {
        id, name: field.key, disabled,
        'aria-invalid': error ? true : undefined,
        'aria-describedby': error ? id + '-error' : undefined,
      },
    }
  })
}
