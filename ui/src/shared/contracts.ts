import type { Appearance } from './appearance.ts'

export type FieldValue = string | number | boolean | null
export type Values = Record<string, FieldValue>

export interface Field {
  key: string
  label: string
  kind: 'text' | 'textarea' | 'boolean' | 'integer' | string
  read: boolean
  create: boolean
  update: boolean
  nullable: boolean
  required: boolean
  filter: boolean
  component?: string
}

export interface Resource {
  key: string
  title: string
  url: string
  fields: Field[]
  canCreate: boolean
}

export interface NavigationLink {
  title: string
  url: string
}

export interface ShellProps {
  navigation?: NavigationLink[]
  homeUrl?: string
  appearance?: Appearance
}

export interface RecordData {
  id: string
  revision?: string
  values: Values
}

export interface ListRecord extends RecordData {
  editUrl?: string
}

export interface ListProps extends ShellProps {
  resource: Resource
  rows?: ListRecord[]
  filters?: Record<string, string>
  page: number
  pageSize: number
  total: number
}

export interface FormProps extends ShellProps {
  resource: Resource
  mode: 'create' | 'edit'
  record?: RecordData
  submitUrl: string
  deleteUrl?: string
}

export interface ErrorProps extends ShellProps {
  status?: number
  error?: { status?: number, message?: string }
}

export interface FieldProps {
  id: string
  field: Field
  disabled: boolean
  invalid?: boolean
  errorId?: string
}

export interface ReactFieldProps extends FieldProps {
  value: FieldValue
  onChange: (value: FieldValue) => void
}

export interface VueFieldProps extends FieldProps {
  modelValue: FieldValue
}
