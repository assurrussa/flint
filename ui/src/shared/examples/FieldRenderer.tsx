import { useState } from 'react'
import { FieldRenderer, type EditorValue, type Field } from '@assurrussa/flint-react'

const field: Field = {
  key: 'title', label: 'Title', kind: 'text',
  read: true, create: true, update: true, nullable: false, required: true, filter: false,
}

export default function Example() {
  const [value, setValue] = useState<EditorValue>('Launch checklist')
  return <FieldRenderer field={field} value={value} onChange={setValue} />
}
