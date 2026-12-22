import { Link, router } from '@inertiajs/react'
import { Fragment, useLayoutEffect, useState } from 'react'

import { DataGrid, type GridNarrowMode } from '../datagrid/react/DataGrid.tsx'
import type { ShellProps } from '../shared/contracts.ts'
import { pageShell } from '../shared/page.ts'
import { gridActions, gridControls, gridLinks, gridProps, rowControlGroups, visitGrid, type GridState, type StandaloneGrid } from '../shared/standaloneGrid.ts'
import { restoreToolbarFocus, type ToolbarControl } from '../shared/toolbarFocus.ts'
import '../shared/list.css'
import '../shared/standaloneGrid.css'
import { useLocale } from './locale.ts'
import { ActiveFilters } from './ActiveFilters.tsx'
import { ListFilters, ListFiltersButton } from './ListFilters.tsx'
import { ListSearch } from './ListSearch.tsx'
import { Icon } from './Icon.tsx'
import { Alert, Button, PageHeader } from './primitives.tsx'
import { RowActions } from './RowActions.tsx'
import { Shell } from './Shell.tsx'

export function StandaloneGridPage({ grid, ...shell }: ShellProps & { grid: StandaloneGrid }) {
  const { language, t } = useLocale()
  const [mode, setMode] = useState<GridNarrowMode>('summary')
  const [state, setState] = useState<GridState>({ busy: false })
  const [actions] = useState(() => gridActions(router, setState))
  useLayoutEffect(() => actions.dispose, [actions])
  const [filtersOpen, setFiltersOpen] = useState(false)
  const controls = gridControls(grid, t)
  useLayoutEffect(() => restoreToolbarFocus(grid), [grid])
  const navigate = (url: string, control?: ToolbarControl, index?: number) => {
    if (!state.busy) visitGrid(router, url, control, index)
  }
  const reset = () => navigate(controls.filterURL(), 'filters')
  const table = gridProps(grid, language, t)

  return <Shell {...pageShell(shell)} title={table.label}>
    <PageHeader tooltip={grid.tooltip && t(grid.tooltip)} title={table.label} hint={grid.description && t(grid.description)}>
      {gridLinks(grid, t)?.map(link => <Link key={link.key} data-flint-tooltip={link.tooltip && t(link.tooltip)} href={link.url} className={link.style}>
        {link.icon && <Icon name={link.icon} />}{link.label}
      </Link>)}
    </PageHeader>
    <section className="flint-panel flint-list flint-standalone-grid" aria-label={table.label}>
      {state.error && <Alert tone={state.saved ? 'warning' : 'error'} actions={<Button variant="secondary" onClick={actions.refresh}>{t('Refresh list')}</Button>}>
        {state.error}
      </Alert>}
      {(grid.searchable || controls.fields.length > 0) && <div className="flint-list-toolbar">
        {grid.searchable && <ListSearch key={controls.search} label={t('Search')} value={controls.search}
          busy={state.busy} onSearch={term => navigate(controls.searchURL(term), term.trim() ? undefined : 'search')} />}
        {controls.fields.length > 0 && <ListFiltersButton open={filtersOpen} count={controls.applied.length}
          onToggle={() => setFiltersOpen(open => !open)} />}
        {!state.error && <button className="flint-button flint-button-secondary flint-list-tool" type="button" disabled={state.busy}
          aria-label={t('Refresh')} title={t('Refresh')} onClick={actions.refresh}>
          <Icon name="refresh" /><span>{t('Refresh')}</span>
        </button>}
      </div>}
      {controls.applied.length > 0 && <ActiveFilters activeFilters={controls.applied} busy={state.busy}
        filtersOpen={filtersOpen} onReset={reset} onRemove={(key, index) => navigate(controls.removeURL(key), 'filters', index)} />}
      {controls.fields.length > 0 && <ListFilters fields={controls.fields} values={controls.values}
        count={controls.applied.length} open={filtersOpen} busy={state.busy} onReset={reset}
        onSubmit={event => {
          event.preventDefault()
          navigate(controls.filterURL(new FormData(event.currentTarget)))
        }} />}
      <DataGrid {...table} busy={state.busy} onNavigate={navigate} onSort={sort => navigate(controls.sortURL(sort))}
        narrowMode={mode} onNarrowModeChange={setMode}
        renderActions={table.rows.some(row => row.actions?.length) ? row =>
          <div className="flint-list-actions">
            {rowControlGroups(row, t).map(({ overflow, controls }) => {
              const buttons = controls.map(({ action, icon, label, style, attrs }) => {
                const content = <>{icon && <Icon name={icon} />}{overflow && label}</>
                return action.method
                  ? <button key={action.key} type="button" className={style} {...attrs} disabled={state.busy || !!state.error}
                      onClick={event => void actions.run(action, event.currentTarget)}>{content}</button>
                  : <Link key={action.key} className={style} href={action.url} {...attrs}>{content}</Link>
              })
              return overflow ? <RowActions key="overflow" label={t('Row actions')}>{buttons}</RowActions>
                : <Fragment key="inline">{buttons}</Fragment>
            })}
          </div> : undefined} />
    </section>
  </Shell>
}
