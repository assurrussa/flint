import type { IconName } from './icons.ts'

export type MetricDeltaTone = 'neutral' | 'info' | 'success' | 'warning' | 'danger'

export interface MetricCardProps {
  label: string
  value: string | number
  delta?: string
  deltaTone?: MetricDeltaTone
  hint?: string
  icon?: IconName
}

export interface CardProps {
  title?: string
  description?: string
  padding?: 'default' | 'compact' | 'none'
}

export interface PopoverProps {
  label: string
  align?: 'start' | 'end'
  open?: boolean
}

export interface DropdownMenuItem {
  key: string
  label: string
  icon?: IconName
  tone?: 'default' | 'danger'
  disabled?: boolean
  separatorBefore?: boolean
  onSelect?: () => void
}

export interface DropdownMenuProps {
  label: string
  icon?: IconName
  items: readonly DropdownMenuItem[]
  align?: 'start' | 'end'
}

export interface EmptyStateProps {
  title: string
  description?: string
  icon?: IconName
}

export interface SkeletonProps {
  lines?: number
  height?: string
  width?: string
  variant?: 'text' | 'circle' | 'rect'
}

export type LayoutGap = 'xs' | 'sm' | 'md' | 'lg'

export interface ColumnsProps {
  cols?: 1 | 2 | 3 | 4
  gap?: LayoutGap
  className?: string
}

export interface StackProps {
  direction?: 'vertical' | 'horizontal'
  gap?: LayoutGap
  align?: 'start' | 'center' | 'end' | 'stretch'
  wrap?: boolean
  className?: string
}

export interface DescriptionListItem {
  key?: string
  label: string
  value: string | number | boolean | null | undefined
}

export interface DescriptionListProps {
  items: readonly DescriptionListItem[]
  columns?: 1 | 2 | 3
  className?: string
}

export interface FieldDisplayProps {
  field: import('./contracts.ts').Field
  value: import('./contracts.ts').FieldValue
  record: Record<string, import('./contracts.ts').FieldValue>
  mode: 'index' | 'detail' | 'form'
}

export interface RowActionsProps {
  label: string
  inline?: boolean
}
