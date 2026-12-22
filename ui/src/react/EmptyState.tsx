import type { ReactNode } from 'react'
import type { EmptyStateProps } from '../shared/primitives.ts'
import { Icon } from './Icon.tsx'
import '../shared/chart.css'

export function EmptyState({ title, description, icon, children }: EmptyStateProps & { children?: ReactNode }) {
  return (
    <div className="flint-empty-state" role="status">
      {icon && <Icon name={icon} />}
      <h3 className="flint-empty-state-title">{title}</h3>
      {description && <p className="flint-empty-state-desc">{description}</p>}
      {children}
    </div>
  )
}
