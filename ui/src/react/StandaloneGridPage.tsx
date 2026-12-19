import { Link, router } from '@inertiajs/react'
import { Fragment, useLayoutEffect, useState } from 'react'

import { DataGrid, type GridNarrowMode } from '../datagrid/react/DataGrid.tsx'
import type { ShellProps } from '../shared/contracts.ts'
import { pageShell } from '../shared/page.ts'
import { gridActions, gridLinks, gridProps, rowControlGroups, type GridState, type StandaloneGrid } from '../shared/standaloneGrid.ts'
import '../shared/list.css'
import '../shared/standaloneGrid.css'
import { useLocale } from './locale.ts'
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
  const table = gridProps(grid, language, t)

  return <Shell {...pageShell(shell)} title={table.label}>
    <PageHeader title={table.label}>
      {gridLinks(grid, t)?.map(link => <Link key={link.key} href={link.url} className={link.style}>
        {link.icon && <Icon name={link.icon} />}{link.label}
      </Link>)}
    </PageHeader>
    <section className="flint-panel flint-list flint-standalone-grid" aria-label={table.label}>
      {state.error && <Alert tone={state.saved ? 'warning' : 'error'} actions={<Button variant="secondary" onClick={actions.refresh}>{t('Refresh list')}</Button>}>
        {state.error}
      </Alert>}
      <DataGrid {...table} busy={state.busy} onNavigate={url => router.visit(url)}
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
