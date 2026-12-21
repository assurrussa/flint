import { router, usePage } from '@inertiajs/react'

import type { ShellProps } from '../shared/contracts.ts'
import { modelFieldsView, type ModelFieldsScreen } from '../shared/modelFields.ts'
import '../shared/modelFields.css'
import { Shell } from './Shell.tsx'
import { TableScroll } from './TableScroll.tsx'
import { useLocale } from './locale.ts'

export function ModelFieldsPage(props: ShellProps) {
  const { t } = useLocale()
  const view = modelFieldsView(usePage().flash?.flintModelFields as ModelFieldsScreen | undefined, t)
  const title = t('Model fields')
  return <Shell {...props} title={title}>
    {view ? <section className="flint-field-map" data-flint-diagnostic>
      <header className="flint-heading">
        <h1>{title}</h1>
        <select aria-label={t('Resource')} className="flint-select" value={view.url}
          onChange={e => router.visit(e.currentTarget.value)}>
          {view.choices.map(c => <option key={c.key} value={c.url}>{c.key}</option>)}
        </select>
      </header>
      <div className="flint-panel">
        <div className="flint-field-map-meta">
          <strong>{view.model}</strong><span>{view.checked}</span>
          {view.missing && <b>{view.missing}</b>}{view.unknown && <b>{view.unknown}</b>}
        </div>
        <TableScroll>
          <table className="flint-table" aria-label={t('Field map')}>
            <thead><tr>{view.columns.map(c => <th key={c} scope="col">{c}</th>)}</tr></thead>
            <tbody>{view.rows.map((row, index) => <tr key={index}>
              <td data-label={view.columns[0]}><div><code>{row.key}</code>{row.kind && <small>{row.kind}</small>}</div></td>
              <td data-label={view.columns[1]}><div><code>{row.name}</code><small>{row.type}</small></div></td>
              <td data-label={view.columns[2]}><div><code>{row.column}</code>{row.table && <small>{row.table}</small>}</div></td>
              <td data-label={view.columns[3]}><div>{row.relation || '—'}{row.target && <small>{row.target}</small>}</div></td>
              <td data-label={view.columns[4]}><div><span data-state={row.status}>{row.label}</span></div></td>
            </tr>)}</tbody>
          </table>
        </TableScroll>
      </div>
    </section> : <section className="flint-panel flint-section">
      <h1>{title}</h1><p>{t('Reload to check access and refresh this field map.')}</p>
      <button type="button" className="flint-button" onClick={() => window.location.reload()}>{t('Reload')}</button>
    </section>}
  </Shell>
}
