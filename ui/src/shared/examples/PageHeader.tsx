import { useState } from 'react'
import { Button, PageHeader } from '@assurrussa/flint-react'

export default function Example() {
  const [count, setCount] = useState(2)
  return (
    <PageHeader title="Articles" hint={count + ' drafts'}>
      <Button icon="plus" onClick={() => setCount(count + 1)}>Add draft</Button>
    </PageHeader>
  )
}
