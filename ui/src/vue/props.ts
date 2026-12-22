import type {
  BatchEditDescriptor, Field, GalleryState, PendingUpload, ProfileField, ProfileFormDescriptor,
  ProfileSection, ProfileValues, RichTextImageOption, RichTextUpload, SectionDescriptor, SectionForm,
} from '../shared/contracts.ts'
import type { BatchEditRefreshReason, BatchEditRowMeta, BatchEditorRequestFn } from '../shared/batchEditor.ts'
import type { FileRemoval } from '../shared/editor.ts'
import type { FileFieldConfig } from '../shared/fileField.ts'
import type { GalleryEditorOptions } from '../shared/galleryEditor.ts'
import type { IconName } from '../shared/icons.ts'
import type { StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import type { SectionFieldSpec } from '../shared/sectionFields.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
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

export interface FileUploadProps {
  id: string
  label: string
  config: FileFieldConfig
  previewAside?: boolean
  required?: boolean
  errorId?: string
  disabled?: boolean
  readOnly?: boolean
  current?: string
  selected?: string
  upload?: UploadStatus
  pending?: PendingUpload
  savedProcessing?: MediaProcessingStatus
  removal?: FileRemoval
  canProcess?: boolean
  processingRequired?: boolean
  retryProcessing?: () => void
}

export interface FormFieldProps {
  id?: string
  label: string
  hint?: string
  error?: string
  required?: boolean
}

export interface PageHeaderProps {
  title: string
  tooltip?: string
  hint?: string
  back?: { url: string; label: string }
}

export interface PanelProps {
  title?: string
  padded?: boolean
}

export interface RichTextEditorProps {
  id: string
  modelValue?: string | null
  value?: string | null
  disabled?: boolean
  required?: boolean
  errorId?: string
  images?: RichTextImageOption[]
  videoChoicesUrl?: string
  mediaUpload?: RichTextUpload
  preset?: Field['richTextPreset']
}

export interface TabsProps {
  items: readonly TabItem[]
  modelValue?: string
  activeKey?: string
  defaultKey?: string
  label?: string
}

export interface GalleryEditorProps {
  id: string
  label: string
  gallery: GalleryState
  options?: GalleryEditorOptions
}

export interface ProfileFormProps {
  nativeForm?: ProfileFormDescriptor
  fields?: ProfileField[]
  sections?: ProfileSection[]
  values?: ProfileValues
  errors?: Record<string, string>
  readOnlyKeys?: string[]
  editableKeys?: string[]
  readOnlyValues?: ProfileValues
  disabled?: boolean
  idPrefix?: string
  formClassName?: string
}

export interface BatchEditorProps {
  edit?: BatchEditDescriptor | null
  rows: ReadonlyArray<BatchEditRowMeta>
  selectedIds?: string[]
  request?: BatchEditorRequestFn
  onRefresh?: (reason: BatchEditRefreshReason) => void | Promise<BatchEditDescriptor | null | undefined | void>
  rowLabel?: (row: BatchEditRowMeta) => string
  onClose?: () => void
}

export interface SectionEditorProps {
  section: SectionDescriptor | SectionForm
  fields?: readonly SectionFieldSpec[]
  save?: StandaloneSectionOptions['save']
  saveLabel?: string
  savedMessage?: string
  useCurrentLabel?: string
  keepDraftLabel?: string
  stoppedMessage?: string
}
