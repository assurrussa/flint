import { useId, useState } from 'react'
import { FormField, Input } from '@assurrussa/flint-react'

export default function Example() {
  const id = useId()
  const [title, setTitle] = useState('A short story')
  const error = title.trim() ? '' : 'Enter a title.'
  return (
    <FormField id={id} label="Post title" error={error} required>
      <Input id={id} value={title} required aria-invalid={!!error}
        aria-describedby={error ? id + '-error' : undefined}
        onChange={event => setTitle(event.currentTarget.value)} />
    </FormField>
  )
}
