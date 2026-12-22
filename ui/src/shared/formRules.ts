import type { Field, FieldRules, FormProps, Repeater, Values, When } from './contracts.ts'

export interface FormField extends Field {
  concealed?: boolean
  inactive?: boolean
  computed?: boolean
  repeater?: Repeater
}

// Public field keys such as "constructor" can coincide with Object methods.
export function fieldEntry<T>(entries: Record<string, T> | undefined, key: string) {
  return entries && Object.hasOwn(entries, key) ? entries[key] : undefined
}

export function controlState(props: FormProps, field: Field, values: Values): FormField {
  const rule = fieldEntry(props.resource.presentation?.rules, field.key)
  const control = applyRules(props.resource.fields, field, values, props.mode, rule, !!props.wizard)
  return translatedControl(control, values)
}

// Only project values already authorized for this particular form or section.
export function translatedControl(field: FormField, values: Readonly<Record<string, unknown>>): FormField {
  if (!field.translationInput || fieldEntry(values, field.key) ||
    (field.key === field.translationInput.source && !field.translationInput.fallback)) return field
  const key = field.translationInput.fallback
  const source = key && fieldEntry(values, key)
  return { ...field, translationHint: typeof source === 'string' && source.trim() ? source : '' }
}

// Skip can clear an optional, non-nullable field. The omitted input leaves
// its Go zero value in the model used to evaluate the next step.
export function omitWizardValue(field: Field, value: Values[string] | undefined) {
  return value === null && !field.nullable && !field.required
}

export function applyRules(fields: Field[], field: Field, values: Values, mode: FormProps['mode'], rule?: FieldRules, wizard = false): FormField {
  if (!rule) return field

  function matches(test: When | undefined): boolean {
    if (!test) return true
    if (test.all) return test.all.every(matches)
    if (test.any) return test.any.some(matches)
    if (!test.field) return false
    let current = fieldEntry(values, test.field)
    const driver = fields.find(item => item.key === test.field)
    if (mode === 'create' && driver && !driver.nullable &&
      (current === undefined || wizard && omitWizardValue(driver, current))) {
      current = driver.kind === 'boolean' ? false : driver.kind === 'integer' ? 0 : ''
    }
    if (driver?.kind === 'integer' && typeof current === 'string' && /^[+-]?[0-9]+$/.test(current)) {
      // Preserve int64 values beyond Number's safe integer range.
      current = current.replace(/^\+/, '').replace(/^(-?)0+(?=\d)/, '$1')
      if (current === '-0') current = '0'
    }
    const present = current != null
    const str = present ? String(current) : ''
    switch (test.op) {
      case undefined:
      case 'eq':
        return present && str === (test.equals ?? '')
      case 'neq':
        return !present || str !== (test.equals ?? '')
      case 'in':
        return present && (test.values ?? []).includes(str)
      case 'not_in':
        return !present || !(test.values ?? []).includes(str)
      case 'empty':
        return !present || str.trim() === ''
      case 'not_empty':
        return present && str.trim() !== ''
      default:
        return false
    }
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
  if (!props.resource.presentation?.rules && !props.reactive?.fields?.length) return supplied
  const result = { ...supplied }
  for (const field of props.reactive?.fields ?? []) {
    if (field.computed) delete result[field.key]
  }
  for (const field of props.resource.fields) {
    if (controlState(props, field, values).inactive) delete result[field.key]
  }
  return result
}
