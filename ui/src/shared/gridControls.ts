import type { Field } from './contracts.ts'
import { confirmAction } from './feedback.ts'
import { currentLocale, translate } from './locale.ts'
import type { createGridViews } from './gridViews.ts'

export type GridViews = ReturnType<typeof createGridViews>
export type GridViewSnapshot = ReturnType<GridViews['getSnapshot']>

// Give labels and amounts room to breathe while keeping identifiers compact.
export function columnMinimum(field: Field) {
  if (field.display) return 88
  if (field.key === 'id') return 80
  if (field.kind === 'datetime') return 184
  if (field.currency || field.kind === 'date') return 136
  if (field.kind === 'boolean' || field.kind === 'integer') return 108
  return 144
}

export function batchCounts(count: number, total: number) {
  const { language } = currentLocale.getState()
  const affected = translate(language, 'Records affected: {count}', { count })
  return count < total ? affected + ' · ' + translate(language, 'Skipped {count}', { count: total - count }) : affected
}

export async function confirmBatch(trigger: EventTarget | null, label: string, count: number, total: number, run: () => void) {
  if (!count || !(trigger instanceof HTMLElement)) return
  const url = window.location.href
  const { language } = currentLocale.getState()
  const confirmed = await confirmAction({
    title: label,
    message: batchCounts(count, total),
    confirmLabel: translate(language, 'Confirm'),
    trigger,
  })
  if (confirmed && window.location.href === url && trigger.isConnected) run()
}
