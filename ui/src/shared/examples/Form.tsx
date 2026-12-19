import { useState } from 'react'
import { Button } from '@assurrussa/flint-react'
import { Form, type FormField } from '@assurrussa/flint-react/form'

export default function Example() {
  const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
  const [title, setTitle] = useState('')
  const [draft, save] = useState('')
  return (
    <Form fields={fields} values={{ title }} onChange={(_, value) => setTitle(String(value))}
      onSubmit={() => save(title.trim())}>
      <Button type="submit">Save draft</Button>
      <output>{draft}</output>
    </Form>
  )
}
