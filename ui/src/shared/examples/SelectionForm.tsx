import { useState } from 'react'
import { SelectionForm, type SelectionField } from '@assurrussa/flint-react/form'

const fields: SelectionField[] = [
  { key: 'title', label: 'Title', kind: 'text' },
  { key: 'services', label: 'Services', kind: 'multiselect', choices: [
    { value: 'delivery', label: 'Delivery' }, { value: 'setup', label: 'Setup' },
  ] },
]

export default function Example() {
  const [title, setTitle] = useState('')
  const [services, setServices] = useState<string[]>([])
  const [draft, save] = useState('')
  return (
    <SelectionForm fields={fields} values={{ title, services }}
      onChange={(_, value) => setTitle(String(value))}
      onSelection={(_, values) => setServices(values)}
      onSubmit={() => save([title, ...services].join(' · '))}>
      <button type="submit">Save draft</button>
      <output>{draft}</output>
    </SelectionForm>
  )
}
