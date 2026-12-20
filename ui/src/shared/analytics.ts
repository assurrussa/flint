import type { Parameters } from './locale.ts'

type Target = { label: string, url: string, active: boolean }
type SearchStats = { clicks: number, impressions: number, ctr: number, position: number }
type SearchReport = {
  totals: SearchStats
  queries: (SearchStats & { query: string })[]
}
type Connection = {
  callback: string
  property?: string
  start: string
  disconnect?: string
  revoke?: string
  choose?: string
  cancel?: string
  options?: { value: string, label: string }[]
  notice?: 'denied' | 'unavailable' | 'unconfirmed' | 'missing' | 'revoked'
}
type Period = { days: number, url: string }
type Day = { date: string, activeUsers: number, views: number }
type Ranking = { label: string, value: number }
type Report = {
  activeUsers: number
  views: number
  daily: Day[]
  pages: Ranking[]
  sessionSources: Ranking[]
  referrers: Ranking[]
  countries: Ranking[]
  browsers: Ranking[]
  operatingSystems: Ranking[]
  events: Ranking[]
}

export type AnalyticsScreen = {
  site: string
  sites?: Target[]
  sources?: Target[]
  settings?: string
  connection?: Connection
  search?: SearchReport
  days: number
  periods: Period[]
  start: string
  end: string
  zone: string
  synced?: string
  status: 'pending' | 'empty' | 'ready' | 'stale' | 'failed' | 'disconnected'
  report?: Report
}

const states = {
  pending: 'Waiting for the first report',
  ready: 'Up to date',
  stale: 'Showing an older report',
  empty: 'No activity for this period',
  failed: 'Could not update the report',
  disconnected: 'This source is disconnected',
}

type Translate = (message: string, parameters?: Parameters) => string

export function analyticsView(screen: AnalyticsScreen, language: string, t: Translate) {
  const { report, connection, search } = screen
  const notices = {
    denied: 'Google connection cancelled',
    unavailable: 'Google connection failed. Try again.',
    unconfirmed: 'Disconnected locally. Check access in your Google account.',
    missing: 'No matching properties are available',
    revoked: 'Google access expired. Reconnect to resume collection.',
  }
  const percent = new Intl.NumberFormat(language, { style: 'percent', maximumFractionDigits: 2 })
  const decimal = new Intl.NumberFormat(language, { maximumFractionDigits: 2 })
  const number = new Intl.NumberFormat(language)
  // The boundaries are property dates, independent of the viewer’s time zone.
  const date = new Intl.DateTimeFormat(language, { month: 'short', day: 'numeric', timeZone: 'UTC' })
  const range = new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeZone: 'UTC' })
  const synced = screen.synced && new Intl.DateTimeFormat(language, {
    day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit',
    timeZone: screen.zone, timeZoneName: 'short',
  }).format(new Date(screen.synced))
  const daily = report?.daily ?? []
  const trend = (key: 'activeUsers' | 'views', label: string, total: number) => {
    const peak = Math.max(1, ...daily.map(day => day[key]))
    return {
      label: t(label),
      total: number.format(total),
      points: daily.map(day => ({
        date: date.format(new Date(day.date)),
        value: number.format(day[key]),
        height: 100 * day[key] / peak + '%',
      })),
    }
  }
  const group = (title: string, metric: string, rows: Ranking[]) => ({
    title: t(title), metric: t(metric),
    rows: rows.map(row => ({ label: row.label, value: number.format(row.value) })),
  })
  return {
    title: t(connection ? 'Analytics connections' : 'Analytics'),
    notice: connection?.notice && t(notices[connection.notice]),
    sites: screen.sites ?? [],
    sources: screen.sources ?? [],
    search: search && {
      columns: ['Clicks', 'Impressions', 'CTR', 'Average position'].map(key => t(key)),
      rows: [search.totals, ...search.queries].map(row => ({
        label: 'query' in row ? String(row.query) : t('All queries'),
        values: [number.format(row.clicks), number.format(row.impressions), percent.format(row.ctr), decimal.format(row.position)],
      })),
    },
    period: range.formatRange(new Date(screen.start), new Date(screen.end)),
    periods: screen.periods.map(period => ({
      ...period, title: t('Last {days} days', { days: period.days }),
    })),
    synced: synced && t('Last sync {time}', { time: synced }),
    status: t(states[screen.status]),
    trends: report ? [trend('activeUsers', 'Active users', report.activeUsers), trend('views', 'Views', report.views)] : [],
    groups: report ? [
      group('Top pages', 'Views', report.pages),
      group('Session sources', 'Sessions', report.sessionSources),
      group('Referring pages', 'Views', report.referrers),
      group('Events', 'Event count', report.events),
      group('Countries', 'Active users', report.countries),
      group('Browsers', 'Active users', report.browsers),
      group('Operating systems', 'Active users', report.operatingSystems),
    ] : [],
  }
}
