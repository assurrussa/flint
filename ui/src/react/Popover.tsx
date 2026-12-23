import { useEffect, useId, useLayoutEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { attachFloatingPosition, supportsAnchorPosition, supportsPopoverApi } from '../shared/popoverPosition.ts'
import type { PopoverProps } from '../shared/primitives.ts'
import '../shared/chart.css'

function anchorIdent(raw: string) {
  return '--flint-pop-' + raw.replace(/[^a-zA-Z0-9_-]/g, '')
}

export function Popover({
  label, align = 'start', open: controlled, trigger, children, onOpenChange,
}: PopoverProps & { trigger?: ReactNode; children?: ReactNode; onOpenChange?: (open: boolean) => void }) {
  const [uncontrolled, setUncontrolled] = useState(false)
  const isOpen = controlled ?? uncontrolled
  const wrapRef = useRef<HTMLDivElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const panelRef = useRef<HTMLDivElement>(null)
  const panelId = useId()
  const anchor = anchorIdent(panelId)
  const onOpenChangeRef = useRef(onOpenChange)
  onOpenChangeRef.current = onOpenChange
  const controlledRef = useRef(controlled)
  controlledRef.current = controlled

  function setOpen(next: boolean) {
    if (controlledRef.current === undefined) setUncontrolled(next)
    onOpenChangeRef.current?.(next)
  }

  useLayoutEffect(() => {
    const panel = panelRef.current
    if (!isOpen || !panel) return
    if (supportsPopoverApi(panel)) {
      try { if (!panel.matches(':popover-open')) panel.showPopover() } catch { /* fallback inline */ }
    }
    const first = panel.querySelector<HTMLElement>('button:not(:disabled), a[href], input:not(:disabled), select:not(:disabled), textarea:not(:disabled), [tabindex]:not([tabindex="-1"])')
    ;(first ?? panel).focus({ preventScroll: true })
    return () => {
      if (supportsPopoverApi(panel)) {
        try { if (panel.matches(':popover-open')) panel.hidePopover() } catch { /* ignore */ }
      }
    }
  }, [isOpen])

  useLayoutEffect(() => {
    const panel = panelRef.current
    if (!isOpen || !panel) return
    return attachFloatingPosition(triggerRef.current, panel, align)
  }, [isOpen, align])

  useEffect(() => {
    if (!isOpen) return
    function onPointer(event: PointerEvent) {
      const target = event.target as Node
      if (wrapRef.current && !wrapRef.current.contains(target) && !panelRef.current?.contains(target)) setOpen(false)
    }
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented) return
      if (event.key === 'Escape') {
        event.preventDefault()
        event.stopPropagation()
        setOpen(false)
        triggerRef.current?.focus()
      }
    }
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('pointerdown', onPointer)
      document.removeEventListener('keydown', onKey, true)
    }
  }, [isOpen])

  const useAnchor = supportsAnchorPosition()
  const triggerStyle = useAnchor ? ({ anchorName: anchor } as unknown as CSSProperties) : undefined
  const panelStyle = useAnchor ? ({ positionAnchor: anchor } as unknown as CSSProperties) : undefined

  return (
    <div className="flint-popover-wrap" ref={wrapRef}>
      <button ref={triggerRef} type="button" className="flint-button flint-button-secondary" style={triggerStyle}
        aria-expanded={isOpen} aria-controls={panelId} onClick={() => setOpen(!isOpen)}>
        {trigger ?? label}
      </button>
      {isOpen && (
        <div ref={panelRef} id={panelId} popover="manual" tabIndex={-1} style={panelStyle}
          className="flint-popover-panel" data-align={align === 'end' ? 'end' : undefined} role="dialog" aria-label={label}>
          {children}
        </div>
      )}
    </div>
  )
}
