import { Link, router } from '@inertiajs/react'

import type { ShellProps } from '../shared/contracts.ts'
import { cellLabel, monitorTime, removeWake, type MonitorCell, type MonitorScreen } from '../shared/monitor.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

function Value({ cell }: { cell: MonitorCell }) {
  const { t, language } = useLocale()
  const label = cellLabel(cell, t)
  return <>
    {cell.remove ? <button type="button" className="flint-button flint-button-secondary" onClick={() => void removeWake(cell, t, () => router.reload())}>{label}</button> : cell.url ? <Link href={cell.url}>{label}</Link> : cell.time ? <>{label && label + ': '}<time dateTime={cell.time} title={cell.time}>{monitorTime(cell.time, cell.localTime, language)}</time></> :
      <span className={cell.tone ? 'flint-monitor-status' : undefined} data-tone={cell.tone}>{label || '–'}</span>}
    {cell.note && <small className="flint-monitor-note">{cellLabel(cell.note, t)}</small>}
  </>
}

export function MonitorPage({ monitor, ...shell }: ShellProps & { monitor: MonitorScreen }) {
  const { t } = useLocale()
  const title = cellLabel(monitor.title, t)
  return <Shell {...shell} title={title}>
    <header className="flint-heading flint-monitor-heading">
      <h1>{title}</h1>
      {monitor.links?.length ? <div className="flint-monitor-links">{monitor.links.map(link =>
        <Link key={link.url} href={link.url!} className="flint-button flint-button-secondary">{cellLabel(link, t)}</Link>)}</div> : null}
    </header>
    {monitor.highlights?.length ? <ul className="flint-monitor-highlights">{monitor.highlights.map((cell, i) =>
      <li key={i}><Value cell={cell} /></li>)}</ul> : null}
    <section className="flint-panel flint-section flint-monitor" aria-labelledby="flint-monitor-description">
      <h2 id="flint-monitor-description">{t(monitor.description)}</h2>
      {monitor.rows.length ? <div className="flint-table-wrap"><table className="flint-table">
        <thead><tr>{monitor.columns.map(column => <th scope="col" key={column}>{t(column)}</th>)}</tr></thead>
        <tbody>{monitor.rows.map((row, i) => <tr key={i}>{row.map((cell, j) =>
          <td key={j}><Value cell={cell} /></td>)}</tr>)}</tbody>
      </table></div> : <p>{monitor.empty && t(monitor.empty)}</p>}
    </section>
  </Shell>
}
