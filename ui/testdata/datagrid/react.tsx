import { useState } from 'react'
import { createRoot } from 'react-dom/client'
import { DataGrid, GridLayoutEditor } from '../../src/datagrid/react/DataGrid.tsx'
import type { GridLayout, GridSort } from '../../src/datagrid/contract.ts'
import { columns, rows } from './data.ts'

function Example() {
  const [search, setSearch] = useState('')
  const [layout, setLayout] = useState<GridLayout>({})
  const [sort, setSort] = useState<GridSort>()
  const [page, setPage] = useState(1)
  const [action, setAction] = useState('')
  const matched = rows.filter(row => row.values.name === search || !search)
  const ordered = sort?.direction === 'ascending' ? [...matched].reverse() : matched
  return <>
    <label>Search <input value={search} onChange={event => { setSearch(event.target.value); setPage(1) }} /></label>
    <GridLayoutEditor columns={columns} layout={layout} onLayoutChange={setLayout} />
    <DataGrid summaryFields={['name', 'team']} columns={columns} layout={layout} onLayoutChange={setLayout} rows={ordered.slice(page - 1, page)}
      label="Directory example" emptyLabel="No matches" sort={sort} onSort={setSort}
      pagination={{ page, pageSize: 1, total: matched.length }} onPage={setPage}
      onAction={(row, selected) => setAction(selected.key + ':' + row.id)} />
    <output>{action}</output>
  </>
}

createRoot(document.getElementById('grid')!).render(<Example />)
