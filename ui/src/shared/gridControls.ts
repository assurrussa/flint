import type { Field } from './contracts.ts'
import { confirmAction } from './feedback.ts'
import { currentLocale, translate } from './locale.ts'
import type { createGridViews } from './gridViews.ts'

export type GridViews = ReturnType<typeof createGridViews>
export type GridViewSnapshot = ReturnType<GridViews['getSnapshot']>

export function gridViewPicker(
  state: Pick<GridViewSnapshot, 'views' | 'active' | 'defaultID' | 'modified'>,
  t: (message: string) => string,
) {
  const active = state.views.find(view => view.id === state.active)
  const options = [{ id: '', name: t('Original view') }, ...state.views].map(({ id, name }) => ({
    id, label: name + (id === state.defaultID ? ' ★' : ''), disabled: false,
  }))
  if (active && state.modified) {
    options.unshift({ id: '~', label: active.name + ' · ' + t('Modified view'), disabled: true })
  }
  const selected = state.modified ? options[0] : options.find(option => option.id === state.active) ?? options[0]
  return { active, options, value: selected.id, title: selected.label }
}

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
