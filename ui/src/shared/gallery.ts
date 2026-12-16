import type { GridColumn, GridLayout, GridRow, GridSort } from '../datagrid/contract.ts'
import type { ShellProps } from './contracts.ts'
import { readGridWorkspace, saveGridWorkspace } from './gridViews.ts'
import { confirmAction, notify } from './feedback.ts'

type Translate = (message: string) => string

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
  return { columns, rows }
}

type GalleryProps = ShellProps & { galleryGridKey?: string }

export function galleryLayout(props: GalleryProps) {
  return props.galleryGridKey ? readGridWorkspace(props, props.galleryGridKey)?.layout ?? {} : {}
}

export async function saveGalleryLayout(props: GalleryProps, layout: GridLayout, t: Translate) {
  const key = props.galleryGridKey
  if (!props.workspace?.url || !key) return
  try {
    await saveGridWorkspace(props, key, { ...readGridWorkspace(props, key), layout })
    notify({ type: 'success', message: t('Table layout saved.') })
  } catch (error) {
    notify({ type: 'error', message: error instanceof Error ? error.message : t('Could not save table layout.') })
  }
}

export function galleryDraft(t: Translate) {
  const title = t('Desk lamp')
  return {
    title, html: '<p><strong>' + title + '</strong></p>',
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
