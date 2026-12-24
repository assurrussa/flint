import type { IconName } from '../shared/icons.ts'
import type { FocusTarget } from '../shared/writeState.ts'
import type { TabItem } from './Tabs.vue'

export type AlertTone = 'info' | 'warning' | 'error' | 'danger' | 'success'

export interface AlertProps {
  tone?: AlertTone
  title?: string
  role?: 'alert' | 'status'
}

export type BadgeTone = 'neutral' | 'info' | 'warning' | 'success' | 'danger'

export interface BadgeProps {
  tone?: BadgeTone
}

export interface ButtonProps {
  variant?: 'primary' | 'secondary' | 'danger'
  icon?: IconName
  loading?: boolean
  disabled?: boolean
  type?: 'button' | 'submit' | 'reset'
}

export interface DialogSurfaceProps {
  open: boolean
  title: string
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
  closeLabel?: string
  focusFallback?: FocusTarget
}

export interface FormFieldProps {
  id?: string
  label: string
  hint?: string
  error?: string
  required?: boolean
}

export interface PanelProps {
  title?: string
  padded?: boolean
}

export interface TabsProps {
  items: readonly TabItem[]
  modelValue?: string
  activeKey?: string
  defaultKey?: string
  label?: string
}
