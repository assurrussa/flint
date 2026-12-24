import { MetricCard } from '@assurrussa/flint-react'

export default function Example() {
  return (
    <MetricCard label="Monthly revenue" value="$48,200" delta="+12.4%" deltaTone="success" hint="Compared to previous 30 days" icon="store" />
  )
}
