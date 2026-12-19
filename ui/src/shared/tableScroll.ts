import { updateScrollFocus } from '../datagrid/layout.ts'

// A static table may have no links or inputs for keyboard users to reach.
export function observeTableScroll(element: HTMLElement) {
  const update = () => updateScrollFocus(element)
  update()
  const observer = new ResizeObserver(update)
  observer.observe(element)
  const table = element.querySelector('table')
  if (table) observer.observe(table)
  return () => observer.disconnect()
}
