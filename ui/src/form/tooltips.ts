// A standalone Form can be extracted without panel or DataGrid assets.
export function formTooltips(form: HTMLFormElement) {
  const doc = form.ownerDocument
  const listeners = new AbortController()
  const options = { capture: true, signal: listeners.signal }
  let current: HTMLElement | undefined
  function hide() {
    if (current) current.hidden = true
    current = undefined
  }
  function show(event: Event) {
    const field = event.target instanceof Element ? event.target.closest('.flint-field') : null
    const tip = field && form.contains(field) ? field.querySelector<HTMLElement>(':scope > [role="tooltip"]') : null
    if (tip === current) return
    hide()
    if (tip) {
      current = tip
      tip.hidden = false
    }
  }
  function leave(event: FocusEvent | PointerEvent) {
    const field = current?.parentElement
    if (!field || (event.relatedTarget instanceof Node && field.contains(event.relatedTarget))) return
    if (event.type === 'pointerout' && (field.matches(':focus-within') || (event as PointerEvent).pointerType === 'touch')) return
    hide()
  }
  form.addEventListener('pointerover', show, options)
  form.addEventListener('pointerout', leave, options)
  form.addEventListener('focusin', show, options)
  form.addEventListener('focusout', leave, options)
  doc.addEventListener('pointerdown', show, options)
  doc.addEventListener('keydown', event => {
    if (event.key !== 'Escape' || !current?.isConnected) return
    event.preventDefault()
    event.stopPropagation()
    hide()
  }, options)
  return () => {
    listeners.abort()
    hide()
  }
}
