// Transport-neutral vocabulary for the React and Vue renderers.
export type GridValue = string | number | boolean | null

export interface GridColumn {
  key: string
  label: string
  sortable?: boolean
}

export interface GridAction {
  key: string
  label: string
}

export interface GridRow {
  id: string
  values: Readonly<Record<string, GridValue>>
  actions?: readonly GridAction[]
}

export interface GridSort {
  key: string
  direction: 'ascending' | 'descending'
}

export interface GridPage {
  page: number
  pageSize: number
  total: number
}

export interface GridProps<Row extends GridRow> {
  columns: readonly GridColumn[]
  rows: readonly Row[]
  label?: string
  emptyLabel: string
  actionsLabel?: string
  busy?: boolean
  sort?: GridSort
  pagination?: GridPage
  previousLabel?: string
  nextLabel?: string
  paginationLabel?: string
  onAction?: (row: Row, action: GridAction) => void
  onSort?: (sort: GridSort) => void
  onPage?: (page: number) => void
}

export function nextSort(column: string, selected?: GridSort): GridSort {
  return { key: column, direction: selected?.key === column && selected.direction === 'ascending' ? 'descending' : 'ascending' }
}
