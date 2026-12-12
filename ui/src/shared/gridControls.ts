import { confirmAction } from './feedback.ts'
import { currentLocale, translate } from './locale.ts'
import type { createGridViews } from './gridViews.ts'

export type GridViews = ReturnType<typeof createGridViews>
export type GridViewSnapshot = ReturnType<GridViews['getSnapshot']>

export async function confirmBatch(trigger: EventTarget | null, label: string, count: number, run: () => void) {
  if (!count || !(trigger instanceof HTMLElement)) return
  const url = window.location.href
  const { language } = currentLocale.getState()
  const confirmed = await confirmAction({
    title: label,
    message: translate(language, 'Records affected: {count}', { count }),
    confirmLabel: translate(language, 'Confirm'),
    trigger,
  })
  if (confirmed && window.location.href === url && trigger.isConnected) run()
}
