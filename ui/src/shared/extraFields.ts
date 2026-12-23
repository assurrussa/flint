import type { Field, FieldValue } from './contracts.ts'

export interface KeyValuePair {
  key: string
  value: string
}

export function objectToPairs(value: unknown): KeyValuePair[] {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return []
  return Object.entries(value as Record<string, unknown>).map(([key, val]) => ({
    key,
    value: val == null ? '' : String(val),
  }))
}

export function pairsToObject(pairs: readonly KeyValuePair[]): Record<string, string> {
  const out: Record<string, string> = Object.create(null) as Record<string, string>
  for (const pair of pairs) {
    const key = pair.key.trim()
    if (key) Object.defineProperty(out, key, { value: pair.value, enumerable: true, configurable: true, writable: true })
  }
  return out
}

export function duplicateKeyValueKeys(pairs: readonly KeyValuePair[]): Set<string> {
  const seen = new Set<string>()
  const dups = new Set<string>()
  for (const pair of pairs) {
    const key = pair.key.trim()
    if (!key) continue
    if (seen.has(key)) dups.add(key)
    else seen.add(key)
  }
  return dups
}

const HEX_COLOR = /^#[0-9a-fA-F]{6}$/

export function normalizeHexColor(value: string): string {
  const trimmed = value.trim()
  if (HEX_COLOR.test(trimmed)) return trimmed.toLowerCase()
  return trimmed
}

export function isValidHexColor(value: string): boolean {
  return HEX_COLOR.test(value.trim())
}

export function normalizeTagList(value: unknown): string[] {
  if (!Array.isArray(value)) return []
  const seen = new Set<string>()
  const out: string[] = []
  for (const item of value) {
    const text = typeof item === 'string' ? item.trim() : ''
    if (!text || seen.has(text)) continue
    seen.add(text)
    out.push(text)
  }
  return out
}

export function appendTags(current: readonly string[], raw: string, maxItems?: number, maxLength?: number): string[] {
  const next = [...current]
  for (const piece of raw.split(',')) {
    const tag = piece.trim()
    if (!tag) continue
    if (maxLength && tag.length > maxLength) continue
    if (next.includes(tag)) continue
    if (maxItems && next.length >= maxItems) break
    next.push(tag)
  }
  return next
}

export type RepeaterItem = Record<string, FieldValue>

export function normalizeRepeaterItems(value: unknown): RepeaterItem[] {
  if (!Array.isArray(value)) return []
  return value.filter((item): item is RepeaterItem => !!item && typeof item === 'object' && !Array.isArray(item))
}

export function createEmptyRepeaterItem(fields: readonly Field[]): RepeaterItem {
  const item: RepeaterItem = {}
  for (const field of fields) {
    if (field.kind === 'boolean') item[field.key] = false
    else if (field.kind === 'tags' || field.kind === 'multiselect') item[field.key] = []
    else if (field.kind === 'color') item[field.key] = '#000000'
    else item[field.key] = ''
  }
  return item
}

export function coerceRepeaterSubfieldValue(kind: string, raw: string, finalize = false): FieldValue {
  if (kind === 'integer') {
    const trimmed = raw.trim()
    if (trimmed === '') return ''
    if (/^-?\d+$/.test(trimmed)) {
      const parsed = Number.parseInt(trimmed, 10)
      if (Number.isSafeInteger(parsed) && (finalize || String(parsed) === trimmed)) return parsed
    }
    return raw
  }
  if (kind === 'float') {
    const trimmed = raw.trim()
    if (trimmed === '') return ''
    const parsed = Number(trimmed)
    if (Number.isFinite(parsed) && (finalize || String(parsed) === trimmed)) return parsed
    return raw
  }
  return raw
}
