import { Link, router } from '@inertiajs/react'
import { csrfToken } from '../shared/csrf.ts'
import { analyticsView, type AnalyticsScreen } from '../shared/analytics.ts'
import '../shared/analytics.css'
import type { ShellProps } from '../shared/contracts.ts'
import { TableScroll } from './TableScroll.tsx'
import { Shell } from './Shell.tsx'
import { useLocale } from './locale.ts'

export function AnalyticsPage({ analytics, ...shell }: ShellProps & { analytics: AnalyticsScreen }) {
  const { language, t } = useLocale()
  const view = analyticsView(analytics, language, t)
  const connection = analytics.connection
  const submit = (url: string, label: string, secondary = false) =>
    <form method="post" action={url}>
      <input type="hidden" name="_token" value={csrfToken()}/>
      <button className={'flint-button' + (secondary ? ' flint-button-secondary' : '')}>{t(label)}</button>
    </form>
  return <Shell {...shell} title={view.title}>
    <header className="flint-heading flint-analytics-heading">
      <h1>{view.title} <span>{analytics.site}</span></h1>
      <div className="flint-analytics-tools">
        {[view.sites, view.sources].map((targets, index) => targets.length > 1 &&
          <select key={index} className="flint-select" aria-label={t(index ? 'Source' : 'Site')}
            value={targets.find(p => p.active)?.url} onChange={e => router.visit(e.currentTarget.value)}>
            {targets.map(target => <option key={target.url} value={target.url}>{target.label}</option>)}
          </select>)}
        {!connection && <select className="flint-select" aria-label={t('Period')}
          value={view.periods.find(p => p.days === analytics.days)?.url}
          onChange={e => router.visit(e.currentTarget.value)}>
          {view.periods.map(period => <option key={period.days} value={period.url}>{period.title}</option>)}
        </select>}
        {analytics.settings && <Link className="flint-button flint-button-secondary" href={analytics.settings}>{t('Analytics connections')}</Link>}
      </div>
    </header>
    {connection ? <section className="flint-panel flint-section flint-analytics-connection">
      <h2>{view.sources.find(p => p.active)?.label}</h2>
      {view.notice && <p role="status">{view.notice}</p>}
      <div>{t('Google redirect URI')}<code>{connection.callback}</code></div>
      {connection.property && <div>{t('Google property')}<code>{connection.property}</code></div>}
      {connection.choose && connection.cancel ? <div className="flint-analytics-tools">
        <form method="post" action={connection.choose} className="flint-analytics-tools">
          <input type="hidden" name="_token" value={csrfToken()}/>
          <select required name="property" aria-label={t('Google property')} className="flint-select" defaultValue="">
            <option disabled value="">{t('Choose a property')}</option>
            {connection.options?.map(option => <option key={option.value} value={option.value}>{option.label}</option>)}
          </select>
          <button className="flint-button">{t('Use this property')}</button>
        </form>
        {submit(connection.cancel, 'Cancel', true)}
      </div> : <div className="flint-analytics-tools">
        {submit(connection.start, connection.property ? 'Change connection' : 'Connect Google')}
        {connection.disconnect && submit(connection.disconnect, 'Disconnect', true)}
      </div>}
      {connection.revoke && <details><summary>{t('Revoke Google access')}</summary>
        <p>{t('Revoking access may affect other Google connections for this account.')}</p>
        {submit(connection.revoke, 'Revoke Google access', true)}
      </details>}
    </section> : <div className="flint-analytics">
      <div className="flint-panel flint-analytics-meta">
        {view.sources.length === 1 && <strong>{view.sources[0].label}</strong>}
        <span>{view.period} · {analytics.zone}</span>
        {view.synced && <time dateTime={analytics.synced}>{view.synced}</time>}
        <span role="status" data-state={analytics.status}>{view.status}</span>
      </div>
      {view.search && <section className="flint-panel flint-section flint-analytics-search">
        <h2>{t('Search queries')}</h2>
        <TableScroll><table aria-label={t('Search queries')}>
          <thead><tr><th scope="col">{t('Query')}</th>{view.search.columns.map(c => <th key={c} scope="col">{c}</th>)}</tr></thead>
          <tbody>{view.search.rows.map((row, i) => <tr key={i}>
            <th scope="row">{row.label}</th>{row.values.map((value, j) => <td key={j}>{value}</td>)}
          </tr>)}</tbody>
        </table></TableScroll>
      </section>}
      {view.trends.map(trend =>
        <section className="flint-panel flint-section" key={trend.label} aria-label={trend.label}>
          <h2>{trend.label}</h2>
          <strong className="flint-analytics-total">{trend.total}</strong>
          <TableScroll><ol className="flint-analytics-trend">
            {trend.points.map(point =>
              <li key={point.date}>
                <span>{point.value}</span>
                <div aria-hidden="true"><i style={{ height: point.height }}/></div>
                <span>{point.date}</span>
              </li>)}
          </ol></TableScroll>
        </section>)}
      {view.groups.map(group =>
        <section className="flint-panel flint-section" key={group.title}>
          <h2>{group.title}</h2>
          {group.rows.length ? <table aria-label={group.title}>
            <thead><tr><th scope="col">{t('Name')}</th><th scope="col">{group.metric}</th></tr></thead>
            <tbody>{group.rows.map(row =>
              <tr key={row.label}><th scope="row">{row.label}</th><td>{row.value}</td></tr>)}</tbody>
          </table> : <p>{t('No data')}</p>}
        </section>)}
    </div>}
  </Shell>
}
