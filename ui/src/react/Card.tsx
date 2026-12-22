import type { ReactNode } from 'react'
import type { CardProps } from '../shared/primitives.ts'
import '../shared/chart.css'

export function Card({
  title, description, padding = 'default', actions, footer, children,
}: CardProps & { actions?: ReactNode; footer?: ReactNode; children?: ReactNode }) {
  return (
    <section className="flint-card" data-padding={padding === 'default' ? undefined : padding}>
      {(title || description || actions) && (
        <header className="flint-card-header">
          <div>
            {title && <h3 className="flint-card-title">{title}</h3>}
            {description && <p className="flint-card-description">{description}</p>}
          </div>
          {actions && <div className="flint-card-actions">{actions}</div>}
        </header>
      )}
      <div>{children}</div>
      {footer && <footer className="flint-card-footer">{footer}</footer>}
    </section>
  )
}
