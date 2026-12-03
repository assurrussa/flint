import type { FieldValue, ListProps } from './contracts.ts'

export function filterValues(form: HTMLFormElement) {
  const filters: Record<string, string> = {}
  new FormData(form).forEach((value, key) => {
    if (typeof value === 'string' && value !== '') filters[key] = value
  })
  return filters
}

export function pageURL(props: ListProps, page: number) {
  const params = new URLSearchParams({ page: String(page) })
  for (const [key, value] of Object.entries(props.filters ?? {})) {
    if (value !== '') params.set(`filter.${key}`, value)
  }
  return `${props.resource.url}?${params}`
}

export function display(value: FieldValue | undefined) {
  if (value === null || value === undefined || value === '') return '—'
  if (typeof value === 'boolean') return value ? 'Yes' : 'No'
  return String(value)
}

export function entryValue(kind: string, input: HTMLInputElement | HTMLTextAreaElement): FieldValue {
  if (kind === 'boolean' && input instanceof HTMLInputElement) return input.checked
  if (kind === 'integer') {
    return input.value === '' ? null : input.value
  }
  return input.value
}
