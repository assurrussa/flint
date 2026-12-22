import type { ReactNode } from 'react'
import type { MetricCardProps } from '../shared/primitives.ts'
import { Icon } from './Icon.tsx'
import { Badge } from './uiPrimitives.tsx'
import '../shared/chart.css'

export function MetricCard({
  label, value, delta, deltaTone = 'neutral', hint, icon, children,
}: MetricCardProps & { children?: ReactNode }) {
  return (
    <section className="flint-metric-card" aria-label={label}>
      <div className="flint-metric-card-top">
        <span>{label}</span>
        {icon && <Icon name={icon} />}
      </div>
      <div className="flint-metric-card-value-row">
        <strong className="flint-metric-card-value">{value}</strong>
        {delta && <Badge tone={deltaTone}>{delta}</Badge>}
      </div>
      {hint && <p className="flint-metric-card-hint">{hint}</p>}
      {children}
    </section>
  )
}
