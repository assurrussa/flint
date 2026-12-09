import type { Field, FieldValue, ListRecord } from './contracts.ts'

/** Only the row's readable values reach a host detail component. */
export interface RecordDetailProps {
  id: string
  values: Readonly<Record<string, FieldValue>>
}

export function recordDetailProps(row: ListRecord, fields: readonly Field[]): RecordDetailProps {
  return { id: row.id, values: Object.fromEntries(fields.filter(field => field.read)
    .filter(field => Object.hasOwn(row.values, field.key))
    .map(field => [field.key, row.values[field.key]])) }
}

export function recordDetailSlot(resource: string) {
  return `flint.resource.${resource}.detail`
}

export function isDialogBackdrop(event: Pick<MouseEvent, 'target' | 'currentTarget' | 'clientX' | 'clientY'>) {
  if (event.target !== event.currentTarget || !(event.currentTarget instanceof HTMLDialogElement)) return false
  const { left, right, top, bottom } = event.currentTarget.getBoundingClientRect()
  return event.clientX < left || event.clientX >= right || event.clientY < top || event.clientY >= bottom
}
