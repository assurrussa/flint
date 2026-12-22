import { Link } from '@inertiajs/react'
import type { ReactNode } from 'react'

import type {
  Field, PendingUpload, RichTextImageOption, RichTextUpload,
} from '../shared/contracts.ts'
import type { FileRemoval } from '../shared/editor.ts'
import type { FileFieldConfig } from '../shared/fileField.ts'
import type { MediaProcessingStatus, UploadStatus } from '../shared/tusUpload.ts'
import { Icon } from './Icon.tsx'
import { ResourceFileField } from './ResourceFileField.tsx'
import { RichTextField } from './RichTextField.tsx'

export {
  Alert, Badge, Button, Drawer, FormField, Modal, Panel, Tabs,
  type AlertProps, type AlertTone, type BadgeProps, type BadgeTone, type ButtonProps,
  type DialogSurfaceProps, type FormFieldProps, type PanelProps, type TabItem, type TabsProps,
} from './uiPrimitives.tsx'

export interface PageHeaderProps {
  tooltip?: string
  title: string
  hint?: string
  back?: { url: string; label: string }
  actions?: ReactNode
  children?: ReactNode
}

export function PageHeader({ title, tooltip, hint, back, actions, children }: PageHeaderProps) {
  return (
    <header className="flint-heading">
      {back?.url && <Link className="flint-button flint-button-secondary flint-editor-back" href={back.url}
        title={back.label} aria-label={back.label}><Icon name="back" /></Link>}
      <div className="flint-heading-meta">
        <h1 tabIndex={tooltip ? 0 : undefined} data-flint-tooltip={tooltip}>{title}</h1>
        {hint && <p className="flint-heading-hint">{hint}</p>}
      </div>
      {(actions || children) && <div className="flint-heading-actions">{actions}{children}</div>}
    </header>
  )
}

export interface RichTextEditorProps {
  id: string
  value?: string | null
  disabled?: boolean
  required?: boolean
  errorId?: string
  images?: RichTextImageOption[]
  videoChoicesUrl?: string
  mediaUpload?: RichTextUpload
  preset?: Field['richTextPreset']
  onChange: (value: string) => void
}

export function RichTextEditor({
  id,
  value,
  disabled = false,
  required = false,
  errorId,
  images,
  videoChoicesUrl,
  mediaUpload,
  preset,
  onChange,
}: RichTextEditorProps) {
  return (
    <RichTextField
      id={id}
      value={value}
      disabled={disabled}
      required={required}
      errorId={errorId}
      images={images}
      videoChoicesUrl={videoChoicesUrl}
      mediaUpload={mediaUpload}
      preset={preset}
      change={onChange}
    />
  )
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
  onSelect: (value?: File, processing?: boolean) => void
  onRetry?: () => void
  onAdopt?: () => void
  onRetryProcessing?: () => void
  onToggleRemoval?: () => void
}

export function FileUpload({
  id,
  label,
  config,
  previewAside = false,
  required,
  errorId,
  disabled = false,
  readOnly = false,
  current,
  selected,
  upload,
  pending,
  savedProcessing,
  removal,
  canProcess,
  processingRequired,
  onSelect,
  onRetry = () => {},
  onAdopt = () => {},
  onRetryProcessing,
  onToggleRemoval = () => {},
}: FileUploadProps) {
  return (
    <ResourceFileField
      id={id}
      label={label}
      config={config}
      previewAside={previewAside}
      required={required}
      errorId={errorId}
      disabled={disabled}
      readOnly={readOnly}
      current={current}
      selected={selected}
      upload={upload}
      pending={pending}
      adopt={onAdopt}
      savedProcessing={savedProcessing}
      removal={removal}
      canProcess={canProcess}
      processingRequired={processingRequired}
      select={onSelect}
      retry={onRetry}
      retryProcessing={onRetryProcessing}
      toggleRemoval={onToggleRemoval}
    />
  )
}
