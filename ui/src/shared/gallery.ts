import type { GridColumn, GridLayout, GridNarrowMode, GridRow, GridSort } from '../datagrid/contract.ts'
import type { Field, ShellProps } from './contracts.ts'
import type { Language } from './locale.ts'
import { slugControl } from './slug.ts'
import { readGridWorkspace, saveGridWorkspace } from './gridViews.ts'
import { workspaceRevision } from './workspace.ts'
import { confirmAction, notify } from './feedback.ts'

type Translate = (message: string) => string

export interface GallerySlug { field: Field, sources: Field[], choices: Record<string, string> }

export function gallerySummary(label: string, strictLimit: boolean, counter: boolean): Field {
  return { key: 'summary', label, kind: 'textarea', read: true, create: true, update: true,
    nullable: false, required: false, filter: false, maxLength: 300, strictLimit, counter }
}

export function galleryStructuredFields(t: Translate) {
  const base = { read: true, create: true, update: true, nullable: false, required: false, filter: false }
  return {
    color: { ...base, key: 'brand_color', label: t('Brand color'), kind: 'color' } as Field,
    meta: { ...base, key: 'metadata', label: t('Metadata'), kind: 'keyvalue', keyValue: { maxPairs: 6 } } as Field,
    markdown: { ...base, key: 'release_notes', label: t('Release notes'), kind: 'markdown' } as Field,
    code: { ...base, key: 'config_snippet', label: t('Config snippet'), kind: 'code', code: { language: 'json', lineNumbers: true, rows: 5 } } as Field,
  }
}

export function gallerySlugControl(sample: GallerySlug, value: string, language: Language) {
  return slugControl(sample.field, sample.sources, { slug: value }, language, { slug: sample.choices })
}

export function galleryGrid(t: Translate, sort?: GridSort, quantity = 24) {
  const columns: GridColumn[] = [
    { key: 'product', label: t('Product'), sortable: true },
    { key: 'sku', label: 'SKU' },
    { key: 'stock', label: t('In stock'), sortable: true },
  ]
  const rows: GridRow[] = [
    { id: '1', values: { product: t('Desk lamp'), sku: 'LT-002', stock: quantity } },
    { id: '2', values: { product: t('Notebook'), sku: 'NB-018', stock: 48 } },
    { id: '3', values: { product: t('Desk mat'), sku: 'DM-105', stock: 3 } },
  ]
  if (sort) rows.sort((a, b) => {
    const x = a.values[sort.key]
    const y = b.values[sort.key]
    const result = typeof x === 'number' && typeof y === 'number' ? x - y : String(x).localeCompare(String(y))
    return sort.direction === 'ascending' ? result : -result
  })
  return { columns, rows, summaryFields: ['product', 'stock'], translate: t }
}

type GalleryProps = ShellProps & { galleryGridKey?: string }

interface GalleryLayout {
  source: GalleryProps
  layout: GridLayout
  narrowMode?: GridNarrowMode
  dirty: boolean
}

// A draft belongs to the revision on which it started. An Inertia refresh may
// supply a newer revision, but cannot lend it to an older unsaved layout.
export function galleryLayout(props: GalleryProps, previous?: GalleryLayout): GalleryLayout {
  const { workspace, galleryGridKey } = props
  if (previous && previous.source.galleryGridKey === galleryGridKey &&
      previous.source.workspace?.scope === workspace?.scope && previous.source.workspace?.url === workspace?.url) {
    const key = 'grid:' + galleryGridKey
    if (previous.dirty || workspaceRevision(previous.source, key) >= workspaceRevision(props, key)) return previous
  }
  const saved = galleryGridKey ? readGridWorkspace(props, galleryGridKey) : undefined
  return { source: { workspace, galleryGridKey }, layout: saved?.layout ?? {}, narrowMode: saved?.narrowMode, dirty: false }
}

export async function saveGalleryLayout({ source, layout, narrowMode }: GalleryLayout, t: Translate) {
  const key = source.galleryGridKey
  if (!source.workspace?.url || !key) return false
  try {
    await saveGridWorkspace(source, key, { ...readGridWorkspace(source, key), layout, narrowMode })
    notify({ type: 'success', message: t('Table layout saved.') })
    return true
  } catch (error) {
    notify({ type: 'error', message: error instanceof Error ? error.message : t('Could not save table layout.') })
    return false
  }
}

export function galleryDraft(t: Translate) {
  const title = t('Desk lamp')
  return {
    title, sku: '', html: '<p><strong>' + title + '</strong></p>',
    body: JSON.stringify({ type: 'doc', content: [{ type: 'paragraph', content: [{ type: 'text', text: title }] }] }),
  }
}

export function galleryNotification(t: Translate) {
  notify({ type: 'success', title: t('Component gallery'), message: t('This is a sample notification.') })
}

export async function confirmGalleryReset(t: Translate, trigger: EventTarget | null) {
  return confirmAction({
    title: t('Reset the example?'), message: t('Your changes on this page will be cleared.'),
    confirmLabel: t('Reset'), trigger: trigger instanceof HTMLElement ? trigger : undefined,
  })
}
