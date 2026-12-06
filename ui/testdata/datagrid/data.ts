import type { GridColumn, GridRow } from '../../src/datagrid/contract.ts'

export const columns: GridColumn[] = [{ key: 'name', label: 'Name', sortable: true }]
export const rows: GridRow[] = [
  { id: '1', values: { name: 'Owner' } },
  { id: '9007199254740993', values: { name: 'Member' }, actions: [{ key: 'edit', label: 'Edit' }] },
]
