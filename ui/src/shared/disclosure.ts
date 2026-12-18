// A popover item is hidden after activation. Restore focus to its trigger.
export function rowActionTrigger(control: HTMLElement): HTMLElement {
  const popup = control.closest('.flint-list-popover')
  return popup?.parentElement?.querySelector<HTMLElement>('[popovertarget]') ?? control
}

export function closeDisclosure(details: HTMLDetailsElement | null) {
  if (!details?.open) return
  details.open = false
  details.querySelector('summary')?.focus()
}

export function handleDisclosure(details: HTMLDetailsElement) {
  function outside(event: MouseEvent) {
    if (details.open && !event.composedPath().includes(details)) details.open = false
  }
  function focusOut(event: FocusEvent) {
    if (event.relatedTarget instanceof Node && !details.contains(event.relatedTarget)) details.open = false
  }
  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !details.open) return
    event.preventDefault()
    event.stopPropagation()
    closeDisclosure(details)
  }
  window.addEventListener('pointerdown', outside)
  details.addEventListener('focusout', focusOut)
  details.addEventListener('keydown', escape)
  return () => {
    window.removeEventListener('pointerdown', outside)
    details.removeEventListener('focusout', focusOut)
    details.removeEventListener('keydown', escape)
  }
}
