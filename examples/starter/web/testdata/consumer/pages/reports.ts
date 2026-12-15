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
