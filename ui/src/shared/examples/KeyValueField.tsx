import { useState } from 'react'
import { KeyValueField, type Field } from '@assurrussa/flint-react'

const field: Field = {
  key: 'meta', label: 'Metadata', kind: 'keyvalue',
  read: true, create: true, update: true, nullable: false, required: false, filter: false,
}

export default function Example() {
  const [meta, setMeta] = useState<Record<string, string>>({ region: 'eu-central' })
  return <KeyValueField id="meta" field={field} value={meta} disabled={false} onChange={setMeta} />
}
