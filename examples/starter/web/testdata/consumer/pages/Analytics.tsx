import { useEffect, useRef, useState } from 'react'
import {
  Alert, IconButton, PageHeader, Panel, Select, Tooltip, panelRequest, type PageProps,
} from '@assurrussa/flint-react'
import { dailyVisits, type Metrics, type Report } from './reports'
import './reports.css'

export default function Analytics({ page, data }: PageProps<Report>) {
  const [metrics, setMetrics] = useState(data.metrics)
  const [failed, setFailed] = useState(false)
  const [pending, setPending] = useState(false)
  const [period, setPeriod] = useState<string>(metrics.period)
  const [day, setDay] = useState(0)
  const days = dailyVisits(metrics)
  const active = useRef<AbortController | undefined>(undefined)
  useEffect(() => () => active.current?.abort(), [])

  async function show(next: string) {
    active.current?.abort()
    const request = new AbortController()
    active.current = request
    setPeriod(next)
    setFailed(false)
    setPending(true)
    try {
      const result = await panelRequest<Metrics>(data.metricsUrl + '?period=' + next, { signal: request.signal })
      if (!result.response.ok) throw new Error()
      if (!request.signal.aborted) {
        setMetrics(result.data)
        if (next !== metrics.period || day >= result.data.daily.length) setDay(0)
      }
    } catch {
      if (!request.signal.aborted) {
        setPeriod(metrics.period)
        setFailed(true)
      }
    } finally {
      if (!request.signal.aborted) setPending(false)
    }
  }

  return <div className="report-dashboard">
    <PageHeader title={page.title} hint={data.description}>
      <div className="report-controls">
        <Tooltip text="Reload the selected period">
          {id => <IconButton icon="refresh" label="Refresh report" aria-describedby={id}
            disabled={pending} onClick={() => void show(period)} />}
        </Tooltip>
        <Select aria-label="Period" value={period} onChange={event => void show(event.target.value)}>
          <option value="week">Last 7 days</option>
          <option value="fortnight">Last 14 days</option>
        </Select>
      </div>
    </PageHeader>
    <Panel title="Site visits">
      <div aria-busy={pending}>
        <strong className="report-total" aria-live="polite">{metrics.total}</strong>
        {days.length ? <>
          <output className="report-day">{days[day]?.label}</output>
          <div className="report-chart" role="radiogroup" aria-label="Daily visits" key={metrics.period}>
            {days.map((item, index) => <label key={index}>
              <input type="radio" name="daily-visits" aria-label={item.label} checked={day === index}
                onChange={() => setDay(index)} />
              <span style={{ height: item.height }} />
              <small aria-hidden="true">{item.tick}</small>
            </label>)}
          </div>
        </> : <Alert tone="info">No visits for this period.</Alert>}
      </div>
      {failed && <Alert>Could not refresh visits. Showing the last report.</Alert>}
    </Panel>
    <Panel title="Traffic sources">
      {metrics.sources.length ? <ul className="report-sources">
        {metrics.sources.map(source => <li key={source.name}>{source.name}<strong>{source.visits}</strong></li>)}
      </ul> : <Alert tone="info">No traffic sources.</Alert>}
    </Panel>
  </div>
}
