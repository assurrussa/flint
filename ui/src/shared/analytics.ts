import type { Parameters } from './locale.ts'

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
  days: number
  periods: Period[]
  start: string
  end: string
  zone: string
  synced?: string
  status: 'pending' | 'empty' | 'ready' | 'stale' | 'failed'
  report?: Report
}

const states = {
  pending: 'Waiting for the first report',
  ready: 'Up to date',
  stale: 'Showing an older report',
  empty: 'No activity for this period',
  failed: 'Could not update the report',
}

type Translate = (message: string, parameters?: Parameters) => string

export function analyticsView(screen: AnalyticsScreen, language: string, t: Translate) {
  const { report } = screen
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
    title: t('Analytics'),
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
