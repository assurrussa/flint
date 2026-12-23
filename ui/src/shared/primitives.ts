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

export interface FieldDisplayProps {
  field: import('./contracts.ts').Field
  value: import('./contracts.ts').FieldValue
  record: Record<string, import('./contracts.ts').FieldValue>
  mode: 'index' | 'detail' | 'form'
}
