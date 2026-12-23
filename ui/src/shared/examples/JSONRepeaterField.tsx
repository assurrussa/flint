import { useState } from 'react'
import { JSONRepeaterField, type Field } from '@assurrussa/flint-react'

const field: Field = {
  key: 'items', label: 'Items', kind: 'json_repeater',
  read: true, create: true, update: true, nullable: false, required: false, filter: false,
  jsonRepeater: {
    reorderable: true,
    fields: [{
      key: 'name', label: 'Name', kind: 'text',
      read: true, create: true, update: true, nullable: false, required: true, filter: false,
    }],
  },
}

export default function Example() {
  const [items, setItems] = useState([{ name: 'Starter kit' }])
  return <JSONRepeaterField id="items" field={field} value={items} disabled={false} onChange={next => setItems(next as { name: string }[])} />
}
