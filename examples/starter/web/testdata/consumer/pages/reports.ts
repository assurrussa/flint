export interface Metrics {
  period: 'week' | 'fortnight'
  daily: number[]
  peak: number
  total: number
  sources: { name: string, visits: number }[]
}

export interface Report {
  description: string
  metricsUrl: string
  metrics: Metrics
}

export function dailyVisits({ daily, peak }: Metrics) {
  return daily.map((visits, index) => {
    const age = daily.length - index
    const date = age === 1 ? 'Yesterday' : age + ' days ago'
    return {
      label: date + ' · ' + visits + (visits === 1 ? ' visit' : ' visits'),
      tick: '−' + age + 'd',
      height: (peak > 0 ? visits / peak * 100 : 0) + '%',
    }
  })
}

export interface Review {
  author: string
  title: string
  url: string
  approveUrl?: string
}

export interface Detail {
  author: string
  title: string
  body: string
  published: boolean
}
