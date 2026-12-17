import type { EditorValue, FieldValue } from './contracts.ts'

// Arrays are native values for JSON and MultiSelect. Other editor arrays
// (for example relationship IDs) don't belong to scalar controls.
export function customFieldValue(kind: string, value?: EditorValue): FieldValue {
  if (!Array.isArray(value) || kind === 'json') return value ?? null
  return kind === 'multiselect' && value.every(item => typeof item === 'string') ? value : null
}
