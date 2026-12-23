import type { SkeletonProps } from '../shared/primitives.ts'
import '../shared/chart.css'

export function Skeleton({ lines, height, width, variant = 'text' }: SkeletonProps) {
  const defaultLines = variant === 'text' ? 3 : 1
  const count = Math.max(1, Math.min(20, lines ?? defaultLines))
  const resolvedHeight = height ?? (variant === 'circle' ? '2.5rem' : variant === 'rect' ? '4rem' : '0.875rem')
  return (
    <div className="flint-skeleton-group" aria-hidden="true">
      {Array.from({ length: count }, (_, idx) => (
        <span key={idx} className="flint-skeleton" data-variant={variant}
          style={{
            height: resolvedHeight,
            width: width ?? (variant === 'circle' ? resolvedHeight : idx === count - 1 && count > 1 && variant === 'text' ? '68%' : '100%'),
          }} />
      ))}
    </div>
  )
}
