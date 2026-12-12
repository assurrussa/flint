import type { GridColumn, GridRow } from '../../src/datagrid/contract.ts'

export const columns: GridColumn[] = [{ key: 'name', label: 'Name', sortable: true }, { key: 'city', label: 'City' }, { key: 'team', label: 'Team' }]
export const rows: GridRow[] = [
  { id: '1', values: { name: 'Owner', city: 'Lyon', team: 'Sales' } },
  { id: '9007199254740993', values: { name: 'Member', city: 'Nice', team: 'Support' }, actions: [{ key: 'edit', label: 'Edit' }] },
]
