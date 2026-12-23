// Transport-neutral vocabulary for the React and Vue renderers.
export type GridValue = string | number | boolean | null | { readonly [key: string]: GridValue } | readonly GridValue[]

export type GridImageDisplay = 'avatar' | 'image'

export type GridNarrowMode = 'table' | 'summary'
export type GridPin = 'left' | 'right'
export type GridDensity = 'compact' | 'standard' | 'spacious'

export interface GridColumnState {
  key: string
  hidden?: boolean
  width?: number
  pin?: GridPin
}

export interface GridLayout {
  columns?: GridColumnState[]
  density?: GridDensity
  stickyHeader?: boolean
}

export interface GridColumn {
  tooltip?: string
  key: string
  label: string
  sortable?: boolean
  /** Minimum automatic width in CSS pixels. Explicit widths take precedence. */
  minWidth?: number
  image?: GridImageDisplay
  imageAlt?: string
}

export interface GridAction {
  tooltip?: string
  key: string
  label: string
}

export interface GridRow {
  fieldTooltips?: Readonly<Record<string, string>>
  id: string
  values: Readonly<Record<string, GridValue>>
  actions?: readonly GridAction[]
  trashed?: boolean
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

export interface GridSummaryItem {
  kind: string
  label: string
  labels?: Readonly<Record<string, string | undefined>>
  value: string
}

export interface GridProps<Row extends GridRow> {
  columns: readonly GridColumn[]
  rows: readonly Row[]
  summaries?: Readonly<Record<string, readonly GridSummaryItem[]>>
  layout?: GridLayout
  /** Opt in to a compact view below 640px. Only visible columns participate. */
  summaryFields?: readonly string[]
  narrowMode?: GridNarrowMode
  onNarrowModeChange?: (mode: GridNarrowMode) => void
  translate?: (message: string) => string
  onLayoutChange?: (layout: GridLayout) => void
  resizeLabel?: (column: GridColumn) => string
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
  pager?: GridPagerData
  sizeLabel?: string
  restartLabel?: string
  onNavigate?: (url: string) => void
}

export function nextSort(column: string, selected?: GridSort): GridSort {
  return { key: column, direction: selected?.key === column && selected.direction === 'ascending' ? 'descending' : 'ascending' }
}

export interface GridPagerData {
  /** Current size for a server pager without a known total. */
  pageSize?: number
  previous?: string
  next?: string
  first?: string
  refresh?: string
  links?: readonly { url?: string, label?: string, active?: boolean }[]
  sizes?: readonly { size: number, url: string }[]
}

export interface GridPagerProps {
  pager: GridPagerData
  pageSize: number
  busy?: boolean
  onNavigate?: (url: string) => void
  label?: string
  previousLabel?: string
  nextLabel?: string
  sizeLabel?: string
  restartLabel?: string
}

export function followGridLink(event: MouseEvent, url: string, onNavigate: GridPagerProps['onNavigate']) {
  if (!onNavigate || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  onNavigate(url)
}

export function changeGridSize(url: string, onNavigate: GridPagerProps['onNavigate']) {
  if (url) {
    if (onNavigate) onNavigate(url)
    else window.location.assign(url)
  }
}
