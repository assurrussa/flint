import type { Field } from './contracts.ts'
import type { MediaProcessingStatus, UploadStep } from './tusUpload.ts'

export type FileFieldConfig = NonNullable<Field['upload']>

export function fileUploadUsesEditor(upload: FileFieldConfig) {
  return upload.mode === 'multipart' && upload.mediaTypes.length === 0
}

export function pendingUploadExpiry(expiresAt: string, language: string) {
  return new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(expiresAt))
}

const names: Record<string, string> = {
  'image/jpeg': 'JPEG', 'image/png': 'PNG', 'image/webp': 'WebP', 'image/gif': 'GIF',
  'video/mp4': 'MP4', 'video/webm': 'WebM',
  'audio/mpeg': 'MP3', 'audio/wav': 'WAV', 'application/pdf': 'PDF', 'text/plain': 'TXT',
}

export function fileFieldHint(upload: FileFieldConfig, language: string) {
  const formats = [...new Set(upload.mediaTypes.map(type => names[type] ?? type))]
  const units = ['B', 'KiB', 'MiB', 'GiB']
  let size = upload.maxBytes, unit = 0
  while (size >= 1024 && unit < units.length - 1) {
    size /= 1024
    unit++
  }
  const limit = size > 0
    ? new Intl.NumberFormat(language, { maximumFractionDigits: 2 }).format(size) + ' ' + units[unit]
    : ''
  return { formats: formats.join(', '), limit }
}

export const fileUploadStatusLabel: Record<UploadStep, string> = {
  uploading: 'Uploading file', finalizing: 'Finalizing file', ready: 'Uploaded, not yet attached', failed: 'Upload failed',
}

export const fileUploadDiscardLabel: Record<UploadStep, string> = {
  uploading: 'Cancel upload', finalizing: 'Do not attach', ready: 'Do not attach', failed: 'Clear selection',
}

export const mediaProcessingLabel: Record<MediaProcessingStatus['state'], string> = {
  pending: 'Preparing compressed copy', ready: 'Compressed copy ready', failed: 'Compression failed; original kept',
}

export const savedFileProcessingLabel: Record<MediaProcessingStatus['state'], string> = {
  pending: 'Processing file', ready: 'Processed file ready', failed: 'Processing failed; original kept',
}
