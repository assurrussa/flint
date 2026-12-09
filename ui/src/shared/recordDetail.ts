import type { Field, FieldValue, ListRecord } from './contracts.ts'

/** Only the row's readable values reach a host detail component. */
export interface RecordDetailProps {
  id: string
  values: Readonly<Record<string, FieldValue>>
}

export function recordDetailProps(row: ListRecord, fields: readonly Field[]): RecordDetailProps {
  return { id: row.id, values: Object.fromEntries(fields.filter(field => field.read)
    .filter(field => Object.hasOwn(row.values, field.key))
    .map(field => [field.key, row.values[field.key]])) }
}

export function recordDetailSlot(resource: string) {
  return `flint.resource.${resource}.detail`
}

export function isDialogBackdrop(event: Pick<MouseEvent, 'target' | 'currentTarget' | 'clientX' | 'clientY'>) {
  if (event.target !== event.currentTarget || !(event.currentTarget instanceof HTMLDialogElement)) return false
  const { left, right, top, bottom } = event.currentTarget.getBoundingClientRect()
  return event.clientX < left || event.clientX >= right || event.clientY < top || event.clientY >= bottom
}

// Inline previews use the already authorized panel file route, never an arbitrary external URL.
export function recordMediaSource(value: FieldValue | undefined): string {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//')) return ''
  try {
    const url = new URL(value, window.location.href)
    return url.origin === window.location.origin ? url.pathname + url.search : ''
  } catch { return '' }
}

export interface RecordAttachment {
  id: string
  label: string
  url: string
  kind?: 'video' | 'file'
}

export interface RecordAttachments {
  link: string
  items: RecordAttachment[]
  failed?: boolean
}

export function recordAttachmentsURL(collection: string, id: string): string {
  return recordMediaSource(collection + '/' + encodeURIComponent(id) + '/detail-attachments')
}

export async function loadRecordAttachments(link: string, signal: AbortSignal): Promise<RecordAttachments> {
  try {
    const response = await fetch(link, { signal, headers: { Accept: 'application/json' }, cache: 'no-store', redirect: 'error' })
    if (!response.ok) return { link, items: [], failed: true }
    const data = await response.json() as { items?: RecordAttachment[] }
    if (!Array.isArray(data.items)) return { link, items: [], failed: true }
    const items = data.items.filter(item => item && typeof item.id === 'string' && typeof item.label === 'string' &&
      (item.kind === undefined || item.kind === 'video' || item.kind === 'file') && recordMediaSource(item.url))
    return { link, items }
  } catch {
    return { link, items: [], failed: true }
  }
}
