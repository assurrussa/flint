import type { ReactNode } from 'react'
import { nextSort, type GridColumn, type GridProps, type GridRow } from '../contract.ts'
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
  return <>
    <div className="datagrid-scroll" aria-busy={busy ?? false}>
      {rows.length ? <table className="datagrid-table" aria-label={props.label}>
        <thead><tr>
          {props.renderLeadingCell && <th scope="col" className="datagrid-leading">{props.renderLeadingHeader?.()}</th>}
          {columns.map(column => <th key={column.key} scope="col" aria-sort={sort?.key === column.key ? sort.direction : undefined}>
            {column.sortable && onSort
              ? <button className="datagrid-sort" type="button" disabled={busy} onClick={() => onSort(nextSort(column.key, sort))}>{column.label}<span className="datagrid-sort-indicator" aria-hidden="true" /></button>
              : column.label}
          </th>)}
          {actions && <th scope="col" className="datagrid-actions">{props.actionsLabel ?? 'Actions'}</th>}
        </tr></thead>
        <tbody>{rows.map(row => <tr key={row.id}>
          {props.renderLeadingCell && <td className="datagrid-leading">{props.renderLeadingCell(row)}</td>}
          {columns.map(column => <td key={column.key}>{renderCell
            ? renderCell(row, column)
            : column.image
              ? <GridImage value={row.values[column.key]} display={column.image} alt={column.imageAlt ?? column.label} />
              : String(row.values[column.key] ?? '')}</td>)}
          {actions && <td className="datagrid-actions">
            {renderActions ? renderActions(row) : <div className="datagrid-action-list">
              {row.actions?.map(action => <button key={action.key} type="button" disabled={busy}
                onClick={() => onAction?.(row, action)}>{action.label}</button>)}
            </div>}
          </td>}
        </tr>)}</tbody>
      </table> : <p className="datagrid-empty" role="status">{props.emptyLabel}</p>}
    </div>
    {props.pager ? <Pager pager={props.pager} pageSize={pagination?.pageSize ?? 0} busy={busy}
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
export type { GridAction, GridColumn, GridPage, GridPagerData, GridProps, GridRow, GridSort, GridValue } from '../contract.ts'
