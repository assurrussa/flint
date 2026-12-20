import { createRoot } from 'react-dom/client'
import readOnly from './readonly.json'
import { DataGrid, Form } from '@assurrussa/flint-react-components'
import { Form as EntryForm } from '@assurrussa/flint-react-components/form'

if (Form !== EntryForm) throw new Error('Form export mismatch')

const rows = [
  { id: '4', values: { title: 'Note' }, actions: [{ key: 'open', label: 'Open' }] },
  readOnly,
]

createRoot(document.getElementById('probe')!).render(
  <DataGrid columns={[{ key: 'title', label: 'Document' }]} rows={rows} emptyLabel="Empty"
    onAction={(row, action) => { document.title = action.key + '-' + row.id }} />
)
