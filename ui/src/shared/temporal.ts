import type { EditorValue } from './contracts.ts'
import type { Language } from './locale.ts'

export function isRangeFilterKind(kind: string): boolean {
  return kind === 'int_range' || kind === 'date_range' || kind === 'decimal_range' || kind === 'number_range'
}

export function parseRange(raw?: string): { from: string, to: string } {
  if (!raw) return { from: '', to: '' }
  const index = raw.indexOf('..')
  if (index < 0) return { from: raw.trim(), to: '' }
  return {
    from: raw.slice(0, index).trim(),
    to: raw.slice(index + 2).trim(),
  }
}

export function formatRange(from: string, to: string): string {
  const start = from.trim()
  const end = to.trim()
  if (!start && !end) return ''
  return `${start}..${end}`
}

export function formatRangeChip(raw: string): string {
  const { from, to } = parseRange(raw)
  if (from && to) return `${from} – ${to}`
  if (from) return `≥ ${from}`
  if (to) return `≤ ${to}`
  return raw
}

function pad2(n: number): string {
  return String(n).padStart(2, '0')
}

export function rfc3339ToLocalInput(value?: unknown): string {
  if (typeof value !== 'string' || !value.trim()) return ''
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return ''
  const year = String(parsed.getFullYear()).padStart(4, '0')
  const month = pad2(parsed.getMonth() + 1)
  const day = pad2(parsed.getDate())
  const hours = pad2(parsed.getHours())
  const minutes = pad2(parsed.getMinutes())
  const seconds = parsed.getSeconds()
  const base = `${year}-${month}-${day}T${hours}:${minutes}`
  return seconds ? `${base}:${pad2(seconds)}` : base
}

export function localInputToRFC3339(raw: string): string | null {
  const trimmed = raw.trim()
  if (!trimmed) return null
  const parsed = new Date(trimmed)
  if (Number.isNaN(parsed.getTime())) return trimmed
  return parsed.toISOString().replace(/\.\d{3}Z$/, 'Z')
}

export function formatDateTimeDisplay(raw: string, language: Language, timeStyle: 'short' | 'medium' = 'short'): string {
  if (!raw.trim()) return '—'
  const parsed = new Date(raw)
  if (Number.isNaN(parsed.getTime())) return raw
  return new Intl.DateTimeFormat(language, { dateStyle: 'medium', timeStyle }).format(parsed)
}

export function formatJSONDraft(value?: unknown): string {
  if (value === null || value === undefined) return ''
  if (typeof value === 'string') return value
  try {
    return JSON.stringify(value, null, 2)
  } catch {
    return ''
  }
}

export function parseJSONDraft(raw: string): { valid: boolean, value: EditorValue } {
  const trimmed = raw.trim()
  if (!trimmed) return { valid: true, value: null }
  try {
    return { valid: true, value: JSON.parse(trimmed) as EditorValue }
  } catch {
    return { valid: false, value: raw }
  }
}
