import type { JSONValue, Values } from './contracts.ts'

// Clone JSON trees explicitly so Vue proxies work too. Never freeze host-owned data.
export function draftCopy<T extends JSONValue>(value: T): T {
  if (value === null || typeof value !== 'object') return value
  const copy = Array.isArray(value) ? value.map(draftCopy)
    : Object.fromEntries(Object.entries(value).map(([key, item]) => [key, draftCopy(item)]))
  return Object.freeze(copy) as T
}

export function sameDraftValue(left: JSONValue, right: JSONValue): boolean {
  if (left === right) return true
  if (!left || !right || typeof left !== 'object' || typeof right !== 'object') return false
  if (Array.isArray(left)) {
    return Array.isArray(right) && left.length === right.length && left.every((item, i) => sameDraftValue(item, right[i]))
  }
  return !Array.isArray(right) && Object.keys(left).length === Object.keys(right).length &&
    Object.keys(left).every(key => Object.hasOwn(right, key) && sameDraftValue(left[key], right[key]))
}

export function completeValues(base: Values, values?: Values): values is Values {
  return !!values && typeof values === 'object' && !Array.isArray(values) &&
    Object.keys(base).length === Object.keys(values).length &&
    Object.keys(base).every(key => Object.hasOwn(values, key) && values[key] !== undefined)
}
