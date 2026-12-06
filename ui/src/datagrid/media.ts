import type { GridValue } from './contract.ts'

// The host authorizes which field is exposed and controls its storage policy.
// Only same-origin paths or HTTPS URLs may be loaded as external images.
export function gridImageURL(value: GridValue | undefined) {
  if (typeof value !== 'string' || !value || /[\s\u0000-\u001f\u007f\\]/.test(value)) return undefined
  if (value.startsWith('/') && !value.startsWith('//')) return value
  if (!value.startsWith('https://')) return undefined
  try {
    const url = new URL(value)
    return !url.username && !url.password ? url.href : undefined
  } catch {
    return undefined
  }
}
