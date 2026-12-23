export interface FloatingBox {
  top: number
  left: number
  right: number
  bottom: number
  width: number
  height: number
}

export interface FloatingSize {
  width: number
  height: number
}

export interface FloatingCoordinates {
  top: number
  left: number
  flippedBlock: boolean
  flippedInline: boolean
}

const edgeMargin = 8
const offsetGap = 6

export function supportsAnchorPosition(): boolean {
  return typeof CSS !== 'undefined' && typeof CSS.supports === 'function' && CSS.supports('position-area: block-end')
}

export function supportsPopoverApi(element?: HTMLElement | null): boolean {
  return !!element && typeof element.showPopover === 'function' && typeof element.hidePopover === 'function'
}

export function computeFloatingPosition(
  anchor: FloatingBox,
  panel: FloatingSize,
  viewport: FloatingSize,
  align: 'start' | 'end' = 'start',
): FloatingCoordinates {
  let top = anchor.bottom + offsetGap
  let flippedBlock = false
  if (top + panel.height + edgeMargin > viewport.height && anchor.top - offsetGap - panel.height >= edgeMargin) {
    top = anchor.top - offsetGap - panel.height
    flippedBlock = true
  }
  top = Math.max(edgeMargin, Math.min(top, Math.max(edgeMargin, viewport.height - panel.height - edgeMargin)))

  let left = align === 'end' ? anchor.right - panel.width : anchor.left
  let flippedInline = false
  if (align === 'start' && left + panel.width + edgeMargin > viewport.width && anchor.right - panel.width >= edgeMargin) {
    left = anchor.right - panel.width
    flippedInline = true
  } else if (align === 'end' && left < edgeMargin && anchor.left + panel.width + edgeMargin <= viewport.width) {
    left = anchor.left
    flippedInline = true
  }
  left = Math.max(edgeMargin, Math.min(left, Math.max(edgeMargin, viewport.width - panel.width - edgeMargin)))

  return { top: Math.round(top), left: Math.round(left), flippedBlock, flippedInline }
}

/**
 * Synchronizes a Top Layer popover panel with its trigger when CSS Anchor
 * Positioning is unavailable. When native anchor positioning is supported,
 * CSS handles placement and flipping without layout reads.
 */
export function attachFloatingPosition(
  trigger: HTMLElement | null,
  panel: HTMLElement | null,
  align: 'start' | 'end' = 'start',
): () => void {
  if (!trigger || !panel || typeof window === 'undefined' || supportsAnchorPosition()) return () => {}

  function place() {
    if (!trigger || !panel) return
    const rect = trigger.getBoundingClientRect()
    const size = { width: panel.offsetWidth || 200, height: panel.offsetHeight || 120 }
    const coords = computeFloatingPosition(rect, size, { width: window.innerWidth, height: window.innerHeight }, align)
    panel.style.position = 'fixed'
    panel.style.margin = '0'
    panel.style.inset = 'auto'
    panel.style.top = `${coords.top}px`
    panel.style.left = `${coords.left}px`
  }

  place()
  const frame = window.requestAnimationFrame(place)
  window.addEventListener('resize', place)
  window.addEventListener('scroll', place, true)
  return () => {
    window.cancelAnimationFrame(frame)
    window.removeEventListener('resize', place)
    window.removeEventListener('scroll', place, true)
    panel.style.removeProperty('position')
    panel.style.removeProperty('margin')
    panel.style.removeProperty('inset')
    panel.style.removeProperty('top')
    panel.style.removeProperty('left')
  }
}
