import type { EditorValue, FieldValue } from './contracts.ts'

// Arrays are native values for JSON and MultiSelect. Other editor arrays
// (for example relationship IDs) don't belong to scalar controls.
export function customFieldValue(kind: string, value?: EditorValue): FieldValue {
  if (kind === 'multiselect') {
    // A custom editor may mutate its working selection before reporting it.
    // Keep the original selection intact for dirty checks and conflict resolution.
    return Array.isArray(value) && value.every(item => typeof item === 'string') ? [...value] : null
  }
  return Array.isArray(value) && kind !== 'json' ? null : value ?? null
}
