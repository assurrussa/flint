// Count code points like Laravel string validation, not HTML maxlength's UTF-16 units.
export interface TextOptions {
  placeholder?: string
  maxLength?: number
  strictLimit?: boolean
  counter?: boolean
  tooltip?: string
}

export function textLimit(field: TextOptions, value: unknown, rejected = false, t: (label: string) => string = key => key) {
  if (!field.maxLength) return undefined
  const count = typeof value === 'string' ? Array.from(value).length : 0
  const over = count > field.maxLength
  const remaining = field.maxLength - count
  const message = rejected ? 'Text rejected. Limit {max}.' : over ? 'Shorten by {count} · Limit {max}' : '{count} left · Limit {max}'
  const label = t(message).replace('{count}', String(Math.abs(remaining))).replace('{max}', String(field.maxLength))
  return { count, remaining, over, visible: !!field.counter || over || rejected, label }
}

// Reject a paste as a unit. A legacy value over the limit can always be shortened.
export function acceptText(field: TextOptions, previous: unknown, input: { value: string }) {
  if (!field.strictLimit || !textLimit(field, input.value)?.over) return true
  const last = typeof previous === 'string' ? previous : ''
  if (Array.from(input.value).length < Array.from(last).length) return true
  input.value = last
  return false
}
