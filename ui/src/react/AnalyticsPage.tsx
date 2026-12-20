import { router } from '@inertiajs/react'
import { analyticsView, type AnalyticsScreen } from '../shared/analytics.ts'
import '../shared/analytics.css'
import type { ShellProps } from '../shared/contracts.ts'
import { TableScroll } from './TableScroll.tsx'
import { Shell } from './Shell.tsx'
import { useLocale } from './locale.ts'

export function AnalyticsPage({ analytics, ...shell }: ShellProps & { analytics: AnalyticsScreen }) {
  const { language, t } = useLocale()
  const view = analyticsView(analytics, language, t)
  return <Shell {...shell} title={view.title}>
    <header className="flint-heading flint-analytics-heading">
      <h1>{view.title} <span>{analytics.site}</span></h1>
      <select className="flint-select" aria-label={t('Period')}
        value={view.periods.find(p => p.days === analytics.days)?.url}
        onChange={e => router.visit(e.currentTarget.value)}>
        {view.periods.map(period => <option key={period.days} value={period.url}>{period.title}</option>)}
      </select>
    </header>
    <div className="flint-analytics">
      <div className="flint-panel flint-analytics-meta">
        <span>{view.period} · {analytics.zone}</span>
        {view.synced && <time dateTime={analytics.synced}>{view.synced}</time>}
        <span role="status" data-state={analytics.status}>{view.status}</span>
      </div>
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
    </div>
  </Shell>
}
