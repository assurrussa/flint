import { useEffect, useRef, useState } from 'react'
import { panelRequest, type PageProps } from '@assurrussa/flint-react'
import type { Metrics, Report } from './reports'
import './reports.css'

export default function Analytics({ page, data }: PageProps<Report>) {
  const [metrics, setMetrics] = useState(data.metrics)
  const [failed, setFailed] = useState(false)
  const [period, setPeriod] = useState<string>(metrics.period)
  const active = useRef<AbortController | undefined>(undefined)
  useEffect(() => () => active.current?.abort(), [])

  async function show(next: string) {
    active.current?.abort()
    const request = new AbortController()
    active.current = request
    setPeriod(next)
    setFailed(false)
    try {
      const result = await panelRequest<Metrics>(data.metricsUrl + '?period=' + next, { signal: request.signal })
      if (!result.response.ok) throw new Error()
      if (!request.signal.aborted) setMetrics(result.data)
    } catch {
      if (!request.signal.aborted) {
        setPeriod(metrics.period)
        setFailed(true)
      }
    }
  }

  return <div className="report-dashboard">
    <header className="flint-heading">
      <div><h1>{page.title}</h1><p>{data.description}</p></div>
      <select aria-label="Period" value={period} onChange={event => void show(event.target.value)}>
        <option value="week">Last 7 days</option>
        <option value="fortnight">Last 14 days</option>
      </select>
    </header>
    <section className="flint-panel flint-section" aria-busy={period !== metrics.period}>
      <h2>Site visits</h2>
      <strong className="report-total">{metrics.total}</strong>
      <div className="report-chart" role="img" aria-label={'Daily visits: ' + metrics.daily.join(', ')}>
        {metrics.daily.map((visits, i) => <span key={i} style={{ height: visits / metrics.peak * 100 + '%' }} title={String(visits)} />)}
      </div>
      <div className="report-axis"><span>{metrics.daily.length} days ago</span><span>Yesterday</span></div>
      {failed && <p role="alert">Could not refresh visits. Showing the last report.</p>}
    </section>
    <section className="flint-panel flint-section">
      <h2>Traffic sources</h2>
      <ul className="report-sources">
        {metrics.sources.map(source => <li key={source.name}>{source.name}<strong>{source.visits}</strong></li>)}
      </ul>
    </section>
  </div>
}
