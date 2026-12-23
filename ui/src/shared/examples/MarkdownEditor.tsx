import { useState } from 'react'
import { MarkdownEditor } from '@assurrussa/flint-react'

export default function Example() {
  const [notes, setNotes] = useState('# Release notes\n\n- Added summaries')
  return <MarkdownEditor id="notes" value={notes} disabled={false} onChange={setNotes} />
}
