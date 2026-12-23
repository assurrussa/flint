import type { ReactNode } from 'react'
import type { ColumnsProps, DescriptionListProps, StackProps } from '../shared/primitives.ts'
import '../shared/display.css'

export function Columns({ cols = 2, gap = 'md', className, children }: ColumnsProps & { children?: ReactNode }) {
  const classes = ['flint-columns', className].filter(Boolean).join(' ')
  return (
    <div className={classes} data-cols={cols} data-gap={gap}>
      {children}
    </div>
  )
}

export function Stack({
  direction = 'vertical', gap = 'md', align, wrap = false, className, children,
}: StackProps & { children?: ReactNode }) {
  const classes = ['flint-stack', className].filter(Boolean).join(' ')
  return (
    <div className={classes} data-direction={direction} data-gap={gap} data-align={align}
      data-wrap={wrap ? 'true' : undefined}>
      {children}
    </div>
  )
}

export function DescriptionList({ items, columns = 1, className }: DescriptionListProps) {
  const classes = ['flint-dl', className].filter(Boolean).join(' ')
  return (
    <dl className={classes} data-cols={columns}>
      {items.map((item, idx) => (
        <div key={item.key ?? `${item.label}-${idx}`} className="flint-dl-item">
          <dt>{item.label}</dt>
          <dd>{item.value == null || item.value === '' ? '—' : String(item.value)}</dd>
        </div>
      ))}
    </dl>
  )
}
