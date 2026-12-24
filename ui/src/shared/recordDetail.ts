import type { Breadcrumb, Field, FieldValue, ListProps, ListRecord } from './contracts.ts'

// Keep the open card in sync with refreshed values, revisions and available actions.
export function viewedRecord(props: Pick<ListProps, 'rows' | 'gridScroll' | 'openRecord'>, id?: string) {
  if (!id) return null
  if (props.openRecord?.id === id) return props.openRecord
  return (props.gridScroll?.data ?? props.rows)?.find(row => row.id === id) ?? null
}

// A result belongs only to this list snapshot. Reopening a card or replacing
// a row after an Inertia reload always starts a fresh authorized request.
export type DetailResult = { source: ListRecord, record?: ListRecord, refresh?: boolean }

export async function loadDetail(source: ListRecord, signal: AbortSignal): Promise<DetailResult> {
  const url = sameOriginRecordURL(source.detailUrl)
  if (!url) return { source, refresh: true }
  try {
    const response = await fetch(url, {
      signal, headers: { Accept: 'application/json' }, cache: 'no-store', redirect: 'error',
    })
    if (!response.ok) return { source, refresh: [401, 403, 404, 409].includes(response.status) }
    const detail = await response.json() as ListRecord
    if (detail.id !== source.id || !detail.values || typeof detail.values !== 'object' || Array.isArray(detail.values)) {
      return { source, refresh: true }
    }
    // Never import action links or old display values from another snapshot.
    return {
      source,
      record: {
        ...source,
        values: detail.values,
        fieldTooltips: detail.fieldTooltips,
        fieldLinks: detail.fieldLinks,
        fileInfo: detail.fileInfo,
        ...(detail.richTextDocs && { richTextDocs: detail.richTextDocs }),
      },
    }
  } catch {
    return { source }
  }
}

export function resolvedDetail(selected: ListRecord | null, result?: DetailResult) {
  if (!selected?.detailUrl) return selected
  return selected === result?.source ? result.record ?? null : null
}

/** Only the row's readable values reach a host detail component. */
export interface RecordDetailProps {
  id: string
  values: Readonly<Record<string, FieldValue>>
}

export function recordDetailProps(row: ListRecord, fields: readonly Field[]): RecordDetailProps {
  return { id: row.id, values: Object.fromEntries(fields.filter(field => field.read && !field.hideOnDetail)
    .filter(field => Object.hasOwn(row.values, field.key))
    .map(field => [field.key, row.values[field.key]])) }
}

export function recordDetailSlot(resource: string) {
  return `flint.resource.${resource}.detail`
}

export function showBreadcrumbs(
  breadcrumbs: readonly Breadcrumb[] | undefined,
  resourceUrl: string,
  backUrl: string,
  heading: string,
): Breadcrumb[] | undefined {
  if (!breadcrumbs?.length) return breadcrumbs ? [...breadcrumbs] : undefined
  const last = breadcrumbs.length - 1
  return breadcrumbs.map((crumb, index) => {
    const next = crumb.url === resourceUrl && backUrl ? { ...crumb, url: backUrl } : { ...crumb }
    if (index === last) {
      next.title = heading
      delete next.titles
    }
    return next
  })
}

export function isDialogBackdrop(event: Pick<MouseEvent, 'target' | 'currentTarget' | 'clientX' | 'clientY'>) {
  if (event.target !== event.currentTarget || !(event.currentTarget instanceof HTMLDialogElement)) return false
  const { left, right, top, bottom } = event.currentTarget.getBoundingClientRect()
  return event.clientX < left || event.clientX >= right || event.clientY < top || event.clientY >= bottom
}

function sameOriginRecordURL(value: FieldValue | undefined): URL | undefined {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//')) return undefined
  try {
    const url = new URL(value, window.location.href)
    // The returned pathname is parsed again as a relative reference. A
    // normalized leading double slash would be interpreted as a host.
    if (url.origin === window.location.origin && !url.pathname.startsWith('//')) return url
  } catch { return undefined }
}

// Inline previews use the authorized file route without a fragment.
export function recordMediaSource(value: FieldValue | undefined): string {
  const url = sameOriginRecordURL(value)
  return url ? url.pathname + url.search : ''
}

// Field links navigate to the full destination, including an in-page anchor.
export function recordFieldHref(value: string | undefined, external = false): string {
  if (external) return externalFieldHref(value)
  const url = sameOriginRecordURL(value)
  return url ? url.pathname + url.search + url.hash : ''
}

function externalFieldHref(value: string | undefined): string {
  if (typeof value !== 'string' || /[\x00-\x20\x7f\\]/.test(value)) return ''
  const authority = /^https:\/\/([^/?#]+)/i.exec(value)?.[1]
  if (!authority || authority.includes('@') || authority.endsWith(':')) return ''
  try {
    const url = new URL(value)
    if (url.protocol === 'https:' && url.hostname && !url.username && !url.password) return url.href
  } catch { return '' }
  return ''
}

export function recordFilePreviewURL(source: string, variant: 'preview' | 'primary' = 'preview'): string {
  if (!source) return ''
  const url = new URL(source, window.location.href)
  url.searchParams.set('variant', variant)
  return url.pathname + url.search
}

// Read sizes only when the record is open, using the same protected file route.
export async function loadRecordFileSizes(row: ListRecord, signal: AbortSignal, fields?: readonly Field[]): Promise<Record<string, number>> {
  const sizes = await Promise.all(Object.keys(row.fileInfo ?? {}).map(async key => {
    if (fields && !fields.some(field => field.key === key && field.read && !field.hideOnDetail)) return null
    const known = row.fileInfo?.[key]?.size
    if (known !== undefined) return [key, known] as const
    const source = recordMediaSource(row.values[key])
    if (!source) return null
    try {
      const url = new URL(source, window.location.href)
      url.searchParams.set('variant', 'metadata')
      const response = await fetch(url, { signal, cache: 'no-store', redirect: 'error' })
      if (!response.ok) return null
      const { size } = await response.json() as { size: number }
      return Number.isSafeInteger(size) && size >= 0 ? [key, size] as const : null
    } catch { return null }
  }))
  return Object.fromEntries(sizes.flatMap(entry => entry ? [entry] : []))
}

export function recordFileSize(size: number, language: string): string {
  const units = ['byte', 'kilobyte', 'megabyte', 'gigabyte', 'terabyte'] as const
  let index = 0
  while (size >= 1000 && index < units.length - 1) {
    size /= 1000
    index++
  }
  return new Intl.NumberFormat(language, { style: 'unit', unit: units[index], unitDisplay: 'short', maximumFractionDigits: 1 }).format(size)
}

export interface RecordAttachment {
  id: string
  label: string
  url: string
  kind?: 'video' | 'file'
  openInNewTab?: boolean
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
