import type { Page } from '@inertiajs/core'

export type ToolbarControl = 'search' | 'filters'
const targets = new WeakMap<object, { control: ToolbarControl, filterIndex?: number }>()

// Only the replacement toolbar should receive focus. An interrupted visit,
// history navigation or moving to another control must not steal it.
export function afterToolbarReset(
  destination: (page: Page) => object | undefined, control: ToolbarControl, filterIndex?: number,
) {
  const trigger = document.activeElement
  return (page: Page) => {
    if (document.activeElement !== trigger) return
    const next = destination(page)
    if (next) targets.set(next, { control, filterIndex })
  }
}

export function restoreToolbarFocus(source: object) {
  const focus = targets.get(source)
  if (!focus) return
  targets.delete(source)
  if (document.activeElement !== document.body) return
  if (focus.filterIndex !== undefined) {
    const buttons = document.querySelectorAll<HTMLButtonElement>('.flint-active-filters button')
    if (buttons.length) {
      buttons[Math.min(focus.filterIndex, buttons.length - 1)].focus()
      return
    }
  }
  const selector = focus.control === 'search' ? '.flint-list-search input' : '[aria-controls="flint-list-filters"]'
  document.querySelector<HTMLElement>(selector)?.focus()
}
