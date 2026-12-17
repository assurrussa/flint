import './desk.css'

export const columns = [
  { key: 'sku', label: 'SKU' },
  { key: 'title', label: 'Title' },
]

type Row = { id: string, values: { sku: string, title: string } }

export interface Desk<Section> {
  rows: Row[]
  sections?: { general: Section, pricing: Section }
}

export function updateRows(rows: Row[], id: string, values: Record<string, unknown>) {
  return rows.map(row => row.id === id ? { ...row, values: {
    sku: String(values.sku ?? row.values.sku),
    title: String(values.title ?? row.values.title),
  } } : row)
}
