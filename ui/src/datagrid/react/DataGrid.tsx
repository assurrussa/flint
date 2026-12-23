import { type ReactNode, useLayoutEffect, useRef, useState } from 'react'
import { type GridViewport, changeColumn, gridHeaders, gridSummary, observeNarrow, maxWidth, minWidth, normalizeGridLayout, observePins, resizeWithKeys, resizeWithPointer } from '../layout.ts'
import { nextSort, type GridColumn, type GridNarrowMode, type GridProps, type GridRow, type GridSummaryItem } from '../contract.ts'
import { cellTooltip, observeTooltips } from '../tooltips.ts'
import '../grid.css'
import { Pager } from './Pager.tsx'
import { GridImage } from './GridImage.tsx'

interface ReactGridProps<Row extends GridRow> extends GridProps<Row> {
  renderCell?: (row: Row, column: GridColumn) => ReactNode
  renderLeadingHeader?: () => ReactNode
  renderLeadingCell?: (row: Row) => ReactNode
  renderActions?: (row: Row) => ReactNode
}

export function DataGrid<Row extends GridRow>(props: ReactGridProps<Row>) {
  const { columns, rows, pagination, sort, busy, onAction, onPage, onSort, renderActions, renderCell } = props
  const actions = Boolean(renderActions || (onAction && rows.some(row => row.actions?.length)))
  const scroll = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => { if (scroll.current) return observeTooltips(scroll.current.ownerDocument) }, [])
  const layout = normalizeGridLayout(columns, props.layout)
  const headers = gridHeaders(columns, layout)
  const pinKey = JSON.stringify(headers.map(head => [head.column.key, head.pin, head.width]))
  const t = props.translate ?? ((text: string) => text)
  const hasSummaries = Boolean(props.summaries && headers.some(({ column }) => (props.summaries?.[column.key]?.length ?? 0) > 0))
  function summaryLabel(item: GridSummaryItem) { return t(item.label || item.kind) }
  const [local, setLocal] = useState<GridNarrowMode>('table')
  const [{ narrow, editing }, setViewport] = useState<GridViewport>({ narrow: false })
  const summary = gridSummary(headers, props.summaryFields, sort)
  const enabled = summary.primary.length > 0
  const compact = enabled && (editing ? editing === 'summary' : narrow && (props.narrowMode ?? local) === 'summary')
  useLayoutEffect(() => {
    if (enabled && scroll.current) return observeNarrow(scroll.current, setViewport)
  }, [enabled])
  function changeMode(mode: GridNarrowMode) {
    if (props.narrowMode === undefined) setLocal(mode)
    props.onNarrowModeChange?.(mode)
  }
  const populated = rows.length > 0 && !compact
  useLayoutEffect(() => {
    if (scroll.current && populated) return observePins(scroll.current)
  }, [populated, pinKey, actions, busy, !!props.onLayoutChange])
  function resize(key: string) {
    return (width?: number) => props.onLayoutChange?.(changeColumn(layout, key, { width }))
  }
  function cell(row: Row, column: GridColumn) {
    if (renderCell) return renderCell(row, column)
    return column.image
      ? <GridImage value={row.values[column.key]} display={column.image} alt={column.imageAlt ?? column.label} />
      : String(row.values[column.key] ?? '')
  }
  function rowActions(row: Row) {
    return renderActions ? renderActions(row) : <div className="datagrid-action-list">
      {row.actions?.map(action => <button key={action.key} type="button" disabled={busy} data-flint-tooltip={action.tooltip}
        onClick={() => onAction?.(row, action)}>{action.label}</button>)}
    </div>
  }
  function values(row: Row, fields: GridColumn[]) {
    return <dl>{fields.map(column => <div key={column.key} data-grid-column={column.key}>
      <dt>{column.label}</dt><dd tabIndex={cellTooltip(row, column) ? 0 : undefined} data-flint-tooltip={cellTooltip(row, column)}>{cell(row, column)}</dd>
    </div>)}</dl>
  }
  return <>
    {enabled && (narrow || compact) && <div className="datagrid-mode" role="group" aria-label={t('Record layout')}>
      <button type="button" disabled={busy || !!editing} aria-pressed={!compact} onClick={() => changeMode('table')}>{t('Table')}</button>
      <button type="button" disabled={busy || !!editing} aria-pressed={compact} onClick={() => changeMode('summary')}>{t('Summary')}</button>
      {editing && <span role="status">{t('Save or cancel cell edits before changing views.')}</span>}
      {compact && onSort && summary.sorts.length > 0 && <select aria-label={t('Sort records')} disabled={busy || !!editing}
        value={summary.selected} onChange={event => {
          const { key, direction } = summary.sorts[Number(event.target.value)]
          onSort({ key, direction })
        }}>
        <option value={-1} disabled>{t('Sort records')}</option>
        {summary.sorts.map(({ label }, i) => <option key={i} value={i}>{label}</option>)}
      </select>}
    </div>}
    <div ref={scroll} className="datagrid-scroll" aria-busy={busy ?? false}
      data-density={layout.density} data-sticky-header={layout.stickyHeader || undefined}>
      {compact && rows.length ? <>
        {props.renderLeadingCell && props.renderLeadingHeader && <div className="datagrid-summary-leading">{props.renderLeadingHeader()}</div>}
        <ul className="datagrid-summary" aria-label={props.label}>
          {rows.map(row => <li key={row.id} data-trashed={row.trashed ? 'true' : undefined}>
            {props.renderLeadingCell && <div className="datagrid-summary-leading">{props.renderLeadingCell(row)}</div>}
            {values(row, summary.primary)}
            {summary.details.length > 0 && <details>
              <summary>{t('Show details')}</summary>
              {values(row, summary.details)}
            </details>}
            {actions && <div className="datagrid-summary-actions">{rowActions(row)}</div>}
          </li>)}
        </ul>
        {hasSummaries && <section className="datagrid-summary-totals" aria-label={t('Summaries')}>
          <strong>{t('Summaries')}</strong>
          <dl>{headers.flatMap(({ column }) => (props.summaries?.[column.key] ?? []).map((item, idx) => (
            <div key={`${column.key}-${item.kind}-${idx}`}>
              <dt>{column.label} · {summaryLabel(item)}</dt>
              <dd>{item.value}</dd>
            </div>
          )))}</dl>
        </section>}
      </> : rows.length ? <table className="datagrid-table" aria-label={props.label}>
        <thead><tr>
          {props.renderLeadingCell && <th scope="col" className="datagrid-leading">{props.renderLeadingHeader?.()}</th>}
          {headers.map(({ column, pin, width, header }) => <th key={column.key} scope="col" data-flint-tooltip={column.tooltip}
            tabIndex={column.tooltip && !(column.sortable && onSort) ? 0 : undefined} aria-label={props.onLayoutChange ? column.label : undefined}
            data-grid-column={column.key} data-grid-pin={pin} style={header} aria-sort={sort?.key === column.key ? sort.direction : undefined}>
            {column.sortable && onSort
              ? <button className="datagrid-sort" type="button" disabled={busy} onClick={() => onSort(nextSort(column.key, sort))}>{column.label}<span className="datagrid-sort-indicator" aria-hidden="true" /></button>
              : column.label}
            {props.onLayoutChange && !busy && <span className="datagrid-resize" tabIndex={0} role="separator" aria-orientation="vertical"
              aria-label={props.resizeLabel?.(column) ?? 'Resize ' + column.label}
              aria-valuemin={minWidth} aria-valuemax={maxWidth} aria-valuenow={width}
              onPointerDown={event => resizeWithPointer(event.nativeEvent, event.currentTarget, resize(column.key))}
              onKeyDown={event => resizeWithKeys(event.nativeEvent, event.currentTarget, resize(column.key))}
              onDoubleClick={() => resize(column.key)()} />}
          </th>)}
          {actions && <th scope="col" className="datagrid-actions">{props.actionsLabel ?? 'Actions'}</th>}
        </tr></thead>
        <tbody>{rows.map(row => <tr key={row.id} data-trashed={row.trashed ? 'true' : undefined}>
          {props.renderLeadingCell && <td className="datagrid-leading">{props.renderLeadingCell(row)}</td>}
          {headers.map(({ column, pin, position }) => <td key={column.key} data-grid-column={column.key}
            tabIndex={cellTooltip(row, column) ? 0 : undefined} data-flint-tooltip={cellTooltip(row, column)}
            data-grid-pin={pin} style={position}>{cell(row, column)}</td>)}
          {actions && <td className="datagrid-actions">
            {rowActions(row)}
          </td>}
        </tr>)}</tbody>
        {hasSummaries && <tfoot><tr>
          {props.renderLeadingCell && <td className="datagrid-leading" />}
          {headers.map(({ column, pin, position }) => {
            const items = props.summaries?.[column.key]
            return <td key={column.key} data-grid-column={column.key} data-grid-pin={pin} style={position}>
              {items && items.length > 0 && <div className="datagrid-summary-cell">
                {items.map((item, idx) => <div key={`${item.kind}-${idx}`} className="datagrid-summary-item">
                  <span className="datagrid-summary-label">{summaryLabel(item)}</span>
                  <span className="datagrid-summary-value">{item.value}</span>
                </div>)}
              </div>}
            </td>
          })}
          {actions && <td className="datagrid-actions" />}
        </tr></tfoot>}
      </table> : <p className="datagrid-empty" role="status">{props.emptyLabel}</p>}
    </div>
    {props.pager ? <Pager pager={props.pager} pageSize={props.pager.pageSize ?? pagination?.pageSize ?? 0} busy={busy}
      label={props.paginationLabel} previousLabel={props.previousLabel} nextLabel={props.nextLabel}
      sizeLabel={props.sizeLabel} restartLabel={props.restartLabel} onNavigate={props.onNavigate} />
    : pagination && onPage && <nav className="datagrid-pagination" aria-label={props.paginationLabel ?? 'Pagination'}>
      <button type="button" disabled={busy || pagination.page <= 1}
        onClick={() => onPage(pagination.page - 1)}>{props.previousLabel ?? 'Previous'}</button>
      <button type="button" disabled={busy || pagination.page * pagination.pageSize >= pagination.total}
        onClick={() => onPage(pagination.page + 1)}>{props.nextLabel ?? 'Next'}</button>
    </nav>}
  </>
}
export type { GridAction, GridColumn, GridColumnState, GridDensity, GridLayout, GridNarrowMode, GridPin, GridPage, GridPagerData, GridProps, GridRow, GridSort, GridSummaryItem, GridValue } from '../contract.ts'
export { normalizeGridLayout, visibleGridColumns } from '../layout.ts'
export { GridLayoutEditor } from './GridLayoutEditor.tsx'
