import type { GridColumn, GridColumnState, GridLayout, GridNarrowMode, GridPin, GridSort } from './contract.ts'

export const minWidth = 64
export const maxWidth = 960

function clampWidth(width: number) {
  return Math.min(maxWidth, Math.max(minWidth, Math.round(width)))
}

// Persist only stable keys and presentation attributes. A stale preference cannot
// create a column, hide a newly declared field, or leave an empty table.
export function normalizeGridLayout(columns: readonly { key: string }[], layout: GridLayout = {}) {
  const remaining = new Set(columns.map(column => column.key))
  const result: GridColumnState[] = []
  for (const state of layout.columns ?? []) {
    if (!remaining.delete(state.key)) continue
    const column: GridColumnState = { key: state.key }
    if (state.hidden) column.hidden = true
    if (state.width && Number.isFinite(state.width)) column.width = clampWidth(state.width)
    if (state.pin === 'left' || state.pin === 'right') column.pin = state.pin
    result.push(column)
  }
  for (const key of remaining) result.push({ key })
  if (result.length && result.every(column => column.hidden)) delete result[0].hidden
  const group = (column: GridColumnState) => column.pin === 'left' ? -1 : column.pin === 'right' ? 1 : 0
  result.sort((a, b) => group(a) - group(b))
  const normalized: GridLayout & { columns: GridColumnState[] } = { columns: result }
  if (layout.stickyHeader) normalized.stickyHeader = true
  if (layout.density && ['compact', 'standard', 'spacious'].includes(layout.density)) normalized.density = layout.density
  return normalized
}

export function visibleGridColumns<T extends { key: string }>(columns: readonly T[], layout?: GridLayout): T[] {
  const source = new Map(columns.map(column => [column.key, column]))
  return normalizeGridLayout(columns, layout).columns.filter(column => !column.hidden).map(column => source.get(column.key)!)
}

type Layout = ReturnType<typeof normalizeGridLayout>
export function changeColumn(layout: Layout, key: string, change: Partial<Omit<GridColumnState, 'key'>>): GridLayout {
  return { ...layout, columns: layout.columns.map(column => column.key === key ? { ...column, ...change } : column) }
}

// A move across a pin group must also move the pin, otherwise normalization
// would immediately return the column to its old group.
export function moveColumn(layout: Layout, key: string, to: number): GridLayout {
  const columns = layout.columns.slice()
  const from = columns.findIndex(column => column.key === key)
  if (from < 0 || !columns[to] || from === to) return layout
  const pin = columns[to].pin
  const [column] = columns.splice(from, 1)
  columns.splice(to, 0, { ...column, pin })
  return { ...layout, columns }
}

export function gridHeaders(columns: readonly GridColumn[], layout: GridLayout | undefined) {
  const source = new Map(columns.map(column => [column.key, column]))
  const current = normalizeGridLayout(columns, layout)
  return current.columns.filter(item => !item.hidden).map(({ key, pin, width }, index) => {
    const offset = 'var(--datagrid-offset-' + index + ', auto)'
    const position = pin === 'left' ? { left: offset } : pin === 'right' ? { right: offset } : {}
    const size = width ? width + 'px' : undefined
    const column = source.get(key)!
    const minimum = column.minWidth && Number.isFinite(column.minWidth) ? clampWidth(column.minWidth) : 112
    return { column, pin, width, position, header: { ...position, width: size, minWidth: size ?? minimum + 'px', maxWidth: size } }
  })
}

// Work from the visible headers, never the row payload. A hidden or unavailable
// field cannot become visible via either the summary or its expanded details.
export function gridSummary(headers: ReturnType<typeof gridHeaders>, fields?: readonly string[], sort?: GridSort) {
  const available = new Map(headers.map(({ column }) => [column.key, column]))
  const primary: GridColumn[] = []
  for (const key of fields ?? []) {
    const column = available.get(key)
    if (column) primary.push(column)
    available.delete(key)
  }
  const sorts: (GridSort & { label: string })[] = []
  for (const { column } of headers) {
    if (!column.sortable) continue
    for (const direction of ['ascending', 'descending'] as const) {
      sorts.push({ key: column.key, direction, label: column.label + (direction === 'ascending' ? ' ↑' : ' ↓') })
    }
  }
  const selected = sorts.findIndex(option => option.key === sort?.key && option.direction === sort.direction)
  return { primary, details: [...available.values()], sorts, selected }
}

export interface GridViewport {
  narrow: boolean
  editing?: GridNarrowMode
}

// A cell renderer can mark a mounted editor with data-grid-editing. Preserve
// the actual DOM tree until the last editor closes, even if the device rotates
// or a pending preference save rolls back while a cell still owns its draft.
export function observeNarrow(container: HTMLElement, changed: (viewport: GridViewport) => void) {
  let previous: GridViewport | undefined
  function measure() {
    const editor = container.querySelector('[data-grid-editing]')
    const editing = editor ? editor.closest('.datagrid-summary') ? 'summary' : 'table' : undefined
    const narrow = container.clientWidth < 640
    if (previous && previous.narrow === narrow && previous.editing === editing) return
    previous = { narrow, editing }
    changed(previous)
  }
  const editors = new MutationObserver(measure)
  editors.observe(container, { childList: true, subtree: true, attributeFilter: ['data-grid-editing'] })
  measure()
  // Changing the mode may also change the observed container's height.
  let frame = 0
  const observer = new ResizeObserver(() => {
    cancelAnimationFrame(frame)
    frame = requestAnimationFrame(measure)
  })
  observer.observe(container)
  return () => {
    cancelAnimationFrame(frame)
    observer.disconnect()
    editors.disconnect()
  }
}

// Leave a fitting table out of the tab order.
export function updateScrollFocus(area: HTMLElement) {
  if (area.scrollWidth > area.clientWidth || area.scrollHeight > area.clientHeight) area.tabIndex = 0
  else area.removeAttribute('tabindex')
}

// Browser layout decides auto widths. Recompute offsets after font, image,
// density or viewport changes, leaving room for an unpinned cell on small screens.
export function observePins(scroll: HTMLElement) {
  const cells = Array.from(scroll.querySelectorAll<HTMLElement>('thead th[data-grid-column]'))
  const pinned = cells.some(cell => cell.dataset.gridPin)
  const handles = cells.map(cell => cell.querySelector<HTMLElement>('.datagrid-resize'))
  function scrollHint() {
    const left = Math.abs(scroll.scrollLeft)
    const rtl = getComputedStyle(scroll).direction === 'rtl'
    const before = left > 1
    const after = left + scroll.clientWidth < scroll.scrollWidth - 1
    scroll.toggleAttribute('data-scroll-left', rtl ? after : before)
    scroll.toggleAttribute('data-scroll-right', rtl ? before : after)
  }
  const actions = scroll.querySelector<HTMLElement>('thead .datagrid-actions')
  function place() {
    updateScrollFocus(scroll)
    scrollHint()
    const widths = cells.map(cell => cell.getBoundingClientRect().width)
    // A keyboard separator still needs its current value for auto-sized columns.
    handles.forEach((handle, i) => {
      if (handle && !cells[i].style.width) handle.setAttribute('aria-valuenow', String(clampWidth(widths[i])))
    })
    if (!pinned) return
    let available = scroll.clientWidth - 96
    function edge(pin: GridPin, offset: number) {
      available -= offset
      for (let n = 0; n < cells.length; n++) {
        const index = pin === 'left' ? n : cells.length - 1 - n
        if (cells[index].dataset.gridPin !== pin) continue
        const fits = widths[index] <= available
        scroll.style.setProperty('--datagrid-offset-' + index, fits ? offset + 'px' : 'auto')
        if (fits) {
          offset += widths[index]
          available -= widths[index]
        }
      }
    }
    // A compact actions cell can itself be sticky on the right.
    edge('right', actions && getComputedStyle(actions).right !== 'auto' ? actions.getBoundingClientRect().width : 0)
    edge('left', 0)
  }
  place()
  const observer = new ResizeObserver(place)
  for (const target of [...(pinned || handles.some(Boolean) ? cells : []), scroll, scroll.querySelector('table'), actions]) {
    if (target) observer.observe(target)
  }
  // A partly visible button can receive keyboard focus without the browser
  // scrolling the rest of it into view. Never move a button under a pointer.
  function revealAction({ target }: FocusEvent) {
    if (!(target instanceof HTMLElement) || !target.matches(':focus-visible') ||
      !target.closest('td.datagrid-actions') || scroll.scrollWidth <= scroll.clientWidth) return
    const box = target.getBoundingClientRect()
    const area = scroll.getBoundingClientRect()
    if (box.left < area.left || box.right > area.right) {
      target.scrollIntoView({ block: 'nearest', inline: 'nearest' })
    }
  }
  scroll.addEventListener('scroll', scrollHint, { passive: true })
  scroll.addEventListener('focusin', revealAction)
  return () => {
    scroll.removeEventListener('focusin', revealAction)
    scroll.removeEventListener('scroll', scrollHint)
    scroll.removeAttribute('tabindex')
    scroll.removeAttribute('data-scroll-left')
    scroll.removeAttribute('data-scroll-right')
    observer.disconnect()
    cells.forEach((_, index) => scroll.style.removeProperty('--datagrid-offset-' + index))
  }
}

type Commit = (width?: number) => void

export function resizeWithKeys(event: KeyboardEvent, handle: HTMLElement, commit: Commit) {
  const current = handle.parentElement!.getBoundingClientRect().width
  const step = event.shiftKey ? 32 : 8
  switch (event.key) {
    case 'ArrowLeft': commit(clampWidth(current - step)); break
    case 'ArrowRight': commit(clampWidth(current + step)); break
    case 'Home': commit(minWidth); break
    case 'End': commit(maxWidth); break
    case 'Delete': case 'Backspace': commit(); break
    default: return
  }
  event.preventDefault()
}

// Resize locally during drag. Send only the final value to the owning app.
export function resizeWithPointer(event: PointerEvent, handle: HTMLElement, commit: Commit) {
  if (event.button !== 0 || !event.isPrimary) return
  event.preventDefault()
  const header = handle.parentElement!
  const initial = header.getBoundingClientRect().width
  const original = { width: header.style.width, minWidth: header.style.minWidth, maxWidth: header.style.maxWidth }
  const width = (e: PointerEvent) => clampWidth(initial + e.clientX - event.clientX)
  const listeners = new AbortController()
  const options = { signal: listeners.signal }
  handle.setPointerCapture(event.pointerId)
  handle.addEventListener('pointermove', e => {
    const size = width(e) + 'px'
    Object.assign(header.style, { width: size, minWidth: size, maxWidth: size })
  }, options)
  function stop(e: PointerEvent) {
    listeners.abort()
    Object.assign(header.style, original)
    if (e.type === 'pointerup' && e.clientX !== event.clientX) commit(width(e))
  }
  handle.addEventListener('pointerup', stop, options)
  handle.addEventListener('lostpointercapture', stop, options)
  handle.addEventListener('pointercancel', stop, options)
}

export interface GridLayoutEditorProps {
  columns: readonly GridColumn[]
  layout: GridLayout
  onLayoutChange: (next: GridLayout) => void
  translate?: (message: string) => string
}

export const densityOptions = [
  ['', 'Use interface density'], ['compact', 'Compact'], ['standard', 'Standard'], ['spacious', 'Spacious'],
] as const

export const pinOptions = [['', 'Unpinned'], ['left', 'Left'], ['right', 'Right']] as const

export function layoutEditor(props: GridLayoutEditorProps) {
  const layout = normalizeGridLayout(props.columns, props.layout)
  const visible = layout.columns.filter(column => !column.hidden).length
  const source = new Map(props.columns.map(column => [column.key, column]))
  const rows = layout.columns.map((item, index) => ({
    ...item, index, label: source.get(item.key)!.label, lastVisible: !item.hidden && visible === 1,
  }))
  function update(change: GridLayout) {
    props.onLayoutChange(normalizeGridLayout(props.columns, { ...layout, ...change }))
  }
  function column(key: string, change: Partial<Omit<GridColumnState, 'key'>>) {
    update(changeColumn(layout, key, change))
  }
  function resize(key: string, input: HTMLInputElement) {
    const width = Number.isFinite(input.valueAsNumber) ? clampWidth(input.valueAsNumber) : undefined
    input.value = width?.toString() ?? ''
    if (width !== rows.find(row => row.key === key)?.width) column(key, { width })
  }
  function move(key: string, to: number) {
    const result = moveColumn(layout, key, to)
    if (layout !== result) update(result)
  }
  const t = props.translate ?? (key => key)
  return { rows, update, column, resize, move, t }
}
