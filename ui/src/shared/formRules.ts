import type { Field, FormProps, Values, When } from './contracts.ts'

export interface FormField extends Field {
  concealed?: boolean
  inactive?: boolean
}

export function controlState(props: FormProps, field: Field, values: Values): FormField {
  const rule = props.resource.presentation?.rules?.[field.key]
  if (!rule) return field

  function matches(test: When | undefined) {
    if (!test) return true
    let current = values[test.field]
    const driver = props.resource.fields.find(item => item.key === test.field)
    if (current === undefined && props.mode === 'create') {
      if (driver && !driver.nullable) {
        current = driver.kind === 'boolean' ? false : driver.kind === 'integer' ? 0 : ''
      }
    }
    if (driver?.kind === 'integer' && typeof current === 'string' && /^[+-]?[0-9]+$/.test(current)) {
      // Preserve int64 values beyond Number's safe integer range.
      current = current.replace(/^\+/, '').replace(/^(-?)0+(?=\d)/, '$1')
      if (current === '-0') current = '0'
    }
    return current != null && String(current) === test.equals
  }

  const concealed = !matches(rule.visibleWhen)
  const inactive = concealed || !matches(rule.editableWhen)
  return {
    ...field, concealed, inactive,
    required: !inactive && (field.required || !!rule.requiredWhen && matches(rule.requiredWhen)),
  }
}

// Draft values stay in memory while hidden, including when a controller is
// changed back. Filter only the submitted data and the dirty patch.
export function writableValues(props: FormProps, values: Values, supplied: Values) {
  if (!props.resource.presentation?.rules) return supplied
  const result = { ...supplied }
  for (const field of props.resource.fields) {
    if (controlState(props, field, values).inactive) delete result[field.key]
  }
  return result
}
