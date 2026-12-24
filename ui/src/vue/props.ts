import type {
  BatchEditDescriptor, EditorValue, Field, FieldChoice, GalleryState, PendingUpload, ProfileField,
  ProfileFormDescriptor, ProfileSection, ProfileValues, RichTextImageOption, RichTextUpload,
  SectionDescriptor, SectionForm, Values,
} from '../shared/contracts.ts'
import type { ChoiceSource } from '../shared/choiceSearch.ts'
import type { BatchEditRefreshReason, BatchEditRowMeta, BatchEditorRequestFn } from '../shared/batchEditor.ts'
import type { FileRemoval } from '../shared/editor.ts'
import type { FileFieldConfig } from '../shared/fileField.ts'
import type { GalleryEditorOptions } from '../shared/galleryEditor.ts'
import type { IconName } from '../shared/icons.ts'
import type { StandaloneSectionOptions } from '../shared/sectionEditor.ts'
import type { SectionFieldSpec } from '../shared/sectionFields.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'

export type {
  AlertProps, AlertTone, BadgeProps, BadgeTone, ButtonProps, DialogSurfaceProps,
  FormFieldProps, PanelProps, TabsProps,
} from './uiProps.ts'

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

export interface PageHeaderProps {
  title: string
  tooltip?: string
  hint?: string
  back?: { url: string; label: string }
}

export interface FieldRendererProps {
  field: Field
  modelValue?: EditorValue
  choices?: FieldChoice[]
  searchUrl?: ChoiceSource
  record?: Values
  error?: string
  disabled?: boolean
  allowEmptySelection?: boolean
  prefix?: string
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
