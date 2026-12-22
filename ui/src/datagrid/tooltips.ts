import type { GridColumn, GridRow } from './contract.ts'

// The same component can be mounted alone, in a panel or alongside another
// bundled component. Share a single live tooltip and listener set per document.
const registry = Symbol.for('flint.tooltips')
type TooltipDocument = Document & { [registry]?: { users: number, remove: () => void } }

export function observeTooltips(doc: TooltipDocument) {
  const layer = doc[registry] ??= { users: 0, remove: install(doc) }
  layer.users++
  return () => {
    if (--layer.users === 0) {
      layer.remove()
      delete doc[registry]
    }
  }
}

export function cellTooltip(row: GridRow, column: GridColumn) {
  const values = row.fieldTooltips
  return (values && Object.hasOwn(values, column.key) && values[column.key]) || column.tooltip
}

function install(doc: Document) {
  const win = doc.defaultView
  if (!win) return () => {}
  const tip = doc.createElement('span')
  tip.className = 'flint-floating-tip'
  tip.id = 'flint-shell-help'
  while (doc.getElementById(tip.id)) tip.id += '-tip'
  tip.setAttribute('role', 'tooltip')
  let target: HTMLElement | undefined
  let described: HTMLElement | undefined
  // An inline editor owns keyboard focus and Escape until it is closed.
  function editingCell(node: HTMLElement) {
    return node.matches('td, dd') && !!node.querySelector('[data-grid-editing]')
  }
  const watch = new MutationObserver(() => {
    if (!target?.isConnected || editingCell(target) || target.dataset.flintTooltip !== tip.textContent ||
        target.closest('[hidden], [inert], dialog:not([open])')) hide()
  })
  function hide() {
    watch.disconnect()
    if (described) {
      const ids = described.getAttribute('aria-describedby')?.split(/\s+/).filter(id => id !== tip.id).join(' ')
      if (ids) described.setAttribute('aria-describedby', ids)
      else described.removeAttribute('aria-describedby')
    }
    tip.remove()
    target = described = undefined
  }
  function show(event: Event) {
    const origin = event.target
    const next = origin instanceof HTMLElement || origin instanceof SVGElement
      ? origin.closest<HTMLElement>('[data-flint-tooltip]') : null
    if (next && editingCell(next)) {
      hide()
      return
    }
    if (!next?.dataset.flintTooltip) {
      if (event.type === 'focusin' || event.type === 'pointerdown') hide()
      return
    }
    // If a child link receives focus, associate the help with the actual
    // control rather than only its enclosing cell or form field.
    const control = origin instanceof HTMLElement && (event.type === 'focusin' || origin === doc.activeElement) ? origin : next
    if (next === target && control === described && next.dataset.flintTooltip === tip.textContent) return
    hide()
    target = next
    described = control
    tip.textContent = next.dataset.flintTooltip
    // The SDK Tooltip slot may already expose its own persistent description.
    const existing = control.getAttribute('aria-describedby')
    const description = next.dataset.flintDescription
    if (!description || !existing?.split(/\s+/).includes(description)) {
      control.setAttribute('aria-describedby', [existing, tip.id].filter(Boolean).join(' '))
    }
    const root = next.closest('dialog[open]') ?? doc.body
    root.append(tip)
    position()
    if (!target) return
    // A partial page update may remove the trigger without a blur or pointerout.
    watch.observe(root, { subtree: true, childList: true, attributes: true,
      attributeFilter: ['hidden', 'inert', 'open', 'data-flint-tooltip'] })
  }
  // Focusing a control may itself scroll the page. Re-anchor the tooltip in
  // that case and ignore queued scroll events from another field.
  function position() {
    if (!target) return
    const rect = target.getBoundingClientRect()
    const viewport = doc.documentElement
    if (rect.bottom <= 0 || rect.top >= viewport.clientHeight || rect.right <= 0 || rect.left >= viewport.clientWidth) {
      hide()
      return
    }
    // The trigger can leave a nested scrollport while still inside the window.
    for (let parent = target.parentElement; parent; parent = parent.parentElement) {
      if (parent === doc.body || parent === viewport) break
      const style = doc.defaultView!.getComputedStyle(parent)
      if (style.overflowX === 'visible' && style.overflowY === 'visible') continue
      const box = parent.getBoundingClientRect()
      if ((style.overflowX !== 'visible' && (rect.right <= box.left || rect.left >= box.right)) ||
          (style.overflowY !== 'visible' && (rect.bottom <= box.top || rect.top >= box.bottom))) {
        hide()
        return
      }
    }
    const margin = 8
    const above = rect.top - tip.offsetHeight - margin
    const top = above >= margin ? above : rect.bottom + margin
    const left = rect.left + (rect.width - tip.offsetWidth) / 2
    tip.style.left = Math.max(margin, Math.min(left, viewport.clientWidth - tip.offsetWidth - margin)) + 'px'
    tip.style.top = Math.max(margin, Math.min(top, viewport.clientHeight - tip.offsetHeight - margin)) + 'px'
  }
  function leave(event: FocusEvent | PointerEvent) {
    if (event.target instanceof Node && !target?.contains(event.target)) return
    if (!target || event.relatedTarget instanceof Node && target.contains(event.relatedTarget)) return
    if (event.type === 'pointerout' && (target.matches(':focus-within') || (event as PointerEvent).pointerType === 'touch')) return
    hide()
  }
  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !target) return
    event.preventDefault()
    event.stopPropagation()
    hide()
  }
  const listeners = new AbortController()
  const options = { signal: listeners.signal, capture: true }
  doc.addEventListener('pointerover', show, options)
  doc.addEventListener('pointerdown', show, options)
  doc.addEventListener('focusin', show, options)
  doc.addEventListener('pointerout', leave, options)
  doc.addEventListener('focusout', leave, options)
  doc.addEventListener('keydown', escape, options)
  doc.addEventListener('scroll', event => {
    if (event.target instanceof Node && target && event.target.contains(target)) position()
  }, options)
  doc.addEventListener('close', hide, options)
  win.addEventListener('resize', position, options)
  win.addEventListener('pagehide', hide, options)
  return () => {
    listeners.abort()
    hide()
  }
}
