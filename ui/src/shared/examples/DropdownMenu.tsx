import { useState } from 'react'
import { DropdownMenu } from '@assurrussa/flint-react'

export default function Example() {
  const [last, setLast] = useState('None')
  return (
    <div>
      <DropdownMenu label="Order actions" icon="more" items={[
        { key: 'export', label: 'Export CSV', icon: 'download', onSelect: () => setLast('Export CSV') },
        { key: 'archive', label: 'Archive', icon: 'trash', tone: 'danger', separatorBefore: true, onSelect: () => setLast('Archive') },
      ]} />
      <p>Selected: {last}</p>
    </div>
  )
}
