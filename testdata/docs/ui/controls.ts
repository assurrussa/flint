import type { FormField as ReactField } from '@assurrussa/flint-react/form'
import type { FormField as VueField } from '@assurrussa/flint-vue/form'

export const reviewFields = [
  { key: 'email', label: 'Contact email', kind: 'text', inputType: 'email', hint: 'Used for review only.' },
  { key: 'fee', label: 'Fee', kind: 'text', inputType: 'number' },
  { key: 'day', label: 'Review date', kind: 'text', inputType: 'date' },
  { key: 'at', label: 'Review time', kind: 'text', inputType: 'time' },
] satisfies ReactField[] & VueField[]

// An existing consumer can still handle every control family exhaustively.
export function valueType(field: ReactField | VueField): 'string' | 'boolean' {
  switch (field.kind) {
    case 'text':
    case 'textarea':
    case 'select':
      return 'string'
    case 'checkbox':
      return 'boolean'
  }
}
