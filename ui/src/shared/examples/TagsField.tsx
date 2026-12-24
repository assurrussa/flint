import { useState } from 'react'
import { TagsField, type Field } from '@assurrussa/flint-react'

const field: Field = {
  key: 'tags', label: 'Tags', kind: 'tags',
  read: true, create: true, update: true, nullable: false, required: false, filter: false,
  tags: { suggestions: ['release', 'urgent'] },
}

export default function Example() {
  const [tags, setTags] = useState<string[]>(['release'])
  return <TagsField id="tags" field={field} value={tags} disabled={false} onChange={setTags} />
}
