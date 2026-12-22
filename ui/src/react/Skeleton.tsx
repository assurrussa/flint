import type { SkeletonProps } from '../shared/primitives.ts'
import '../shared/chart.css'

export function Skeleton({ lines = 3, height = '0.875rem', width }: SkeletonProps) {
  const count = Math.max(1, Math.min(20, lines))
  return (
    <div className="flint-skeleton-group" aria-hidden="true">
      {Array.from({ length: count }, (_, idx) => (
        <span key={idx} className="flint-skeleton"
          style={{ height, width: width ?? (idx === count - 1 && count > 1 ? '68%' : '100%') }} />
      ))}
    </div>
  )
}
