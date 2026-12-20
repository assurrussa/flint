import { createApp, h } from 'vue'
import readOnly from './readonly.json'
import { DataGrid, Form } from '@assurrussa/flint-vue-components'
import { Form as EntryForm } from '@assurrussa/flint-vue-components/form'

if (Form !== EntryForm) throw new Error('Form export mismatch')

const rows = [
  { id: '4', values: { title: 'Note' }, actions: [{ key: 'open', label: 'Open' }] },
  readOnly,
]

createApp({
  render: () => h(DataGrid, {
    columns: [{ key: 'title', label: 'Document' }], rows, emptyLabel: 'Empty',
    onAction: (row, action) => { document.title = action.key + '-' + row.id },
  }),
}).mount('#probe')
