import { useState } from 'react'
import { DataGrid } from '@assurrussa/flint-react-components/datagrid'
import { Form, type FormField } from '@assurrussa/flint-react-components/form'

const fields: FormField[] = [{ key: 'title', label: 'Post title', kind: 'text' }]
const columns = [{ key: 'title', label: 'Drafts' }]

export default function DraftList() {
  const [titles, setTitles] = useState(['A weekend by the coast'])
  const [title, setTitle] = useState('')
  const [error, setError] = useState('')
  const rows = titles.map((title, id) => ({ id: String(id), values: { title } }))

  function add() {
    if (!title.trim()) {
      setError('Enter a title.')
      return
    }
    setTitles([...titles, title.trim()])
    setTitle('')
    setError('')
  }

  return <>
    <Form fields={fields} values={{ title }} errors={{ title: error }}
      onChange={(_, value) => setTitle(String(value))} onSubmit={add}>
      <button type="submit">Add draft</button>
    </Form>
    <DataGrid columns={columns} rows={rows} emptyLabel="No drafts" />
  </>
}
