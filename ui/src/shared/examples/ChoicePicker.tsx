import { useState } from 'react'
import { ChoicePicker, type ChoiceValue } from '@assurrussa/flint-react'

const authors = [{ label: 'Anne', value: '7' }, { label: 'Mark', value: '9' }]
async function search(term: string) {
  return authors.filter(author => author.label.toLowerCase().includes(term.toLowerCase()))
}

export default function Example() {
  const [author, setAuthor] = useState<ChoiceValue>(null)
  return <ChoicePicker id="author" label="Author" source={search} value={author} onChange={setAuthor} />
}
