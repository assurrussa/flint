import type { PageProps } from '@assurrussa/flint-react'

type Counts = { daily: number[], metricsUrl: string }

export default function Analytics({ page, data }: PageProps<Counts>) {
  return <>
    <h1>{page.title}</h1>
    <ol aria-label="Daily visits">
      {data.daily.map((count, day) => <li key={day}>{count}</li>)}
    </ol>
  </>
}
