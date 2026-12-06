// Transport-neutral vocabulary for the React and Vue renderers.
export type GridValue = string | number | boolean | null

export type GridImageDisplay = 'avatar' | 'image'

export interface GridColumn {
  key: string
  label: string
  sortable?: boolean
  image?: GridImageDisplay
  imageAlt?: string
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
  paginationOptions?: GridPagination
  navigation?: GridNavigation
  moreLabel?: string
  restartLabel?: string
  sizeLabel?: string
  onVisit?: (visit: GridVisit) => void
}

export function nextSort(column: string, selected?: GridSort): GridSort {
  return { key: column, direction: selected?.key === column && selected.direction === 'ascending' ? 'descending' : 'ascending' }
}

export interface GridPagination {
  strategy?: 'counted' | 'simple' | 'cursor'
  style?: 'simple' | 'links' | 'load-more'
  defaultSize?: number
  sizes?: readonly number[]
}

export interface GridNavigation {
  restart?: boolean
  previous?: boolean
  next?: boolean
  previousCursor?: string
  nextCursor?: string
}

export interface GridVisit {
  page?: number
  cursor?: string
  size?: number
  append?: boolean
}

export interface GridPagerProps {
  page: GridPage
  options?: GridPagination
  navigation?: GridNavigation
  busy?: boolean
  onVisit: (visit: GridVisit) => void
  href?: (visit: GridVisit) => string
  label?: string
  previousLabel?: string
  nextLabel?: string
  moreLabel?: string
  restartLabel?: string
  sizeLabel?: string
}

export function gridPageLinks(page: GridPage, options?: GridPagination, navigation?: GridNavigation) {
  const cursor = options?.strategy === 'cursor'
  const last = page.total < 0 ? 0 : Math.min(100_000, Math.max(1, Math.ceil(page.total / page.pageSize)))
  const previous: GridVisit | undefined = cursor
    ? (navigation?.previousCursor ? { cursor: navigation.previousCursor } : undefined)
    : (page.page > 1 ? { page: page.page - 1 } : undefined)
  const next: GridVisit | undefined = cursor
    ? (navigation?.nextCursor ? { cursor: navigation.nextCursor } : undefined)
    : ((last > 0 ? page.page < last : navigation?.next === true) ? { page: page.page + 1 } : undefined)
  const numbers: (number | null)[] = []
  if (options?.style === 'links' && last > 1) {
    const current = Math.min(page.page, last)
    const first = Math.max(2, Math.min(current - 2, last - 4))
    const end = Math.min(last - 1, Math.max(current + 2, 5))
    numbers.push(1)
    if (first > 2) numbers.push(null)
    for (let number = first; number <= end; number++) numbers.push(number)
    if (end < last - 1) numbers.push(null)
    numbers.push(last)
  }
  return { previous, next, numbers }
}

export function followGridLink(event: MouseEvent, visit: GridVisit, onVisit: GridPagerProps['onVisit']) {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  onVisit(visit)
}
