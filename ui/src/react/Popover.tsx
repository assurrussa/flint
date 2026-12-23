import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import type { PopoverProps } from '../shared/primitives.ts'
import '../shared/chart.css'

export function Popover({
  label, align = 'start', open: controlled, trigger, children, onOpenChange,
}: PopoverProps & { trigger?: ReactNode; children?: ReactNode; onOpenChange?: (open: boolean) => void }) {
  const [uncontrolled, setUncontrolled] = useState(false)
  const isOpen = controlled ?? uncontrolled
  const wrapRef = useRef<HTMLDivElement>(null)
  const panelId = useId()
  const onOpenChangeRef = useRef(onOpenChange)
  onOpenChangeRef.current = onOpenChange
  const controlledRef = useRef(controlled)
  controlledRef.current = controlled

  function setOpen(next: boolean) {
    if (controlledRef.current === undefined) setUncontrolled(next)
    onOpenChangeRef.current?.(next)
  }

  useEffect(() => {
    if (!isOpen) return
    function onPointer(event: PointerEvent) {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) setOpen(false)
    }
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented) return
      if (event.key === 'Escape') {
        setOpen(false)
        wrapRef.current?.querySelector<HTMLButtonElement>('button')?.focus()
      }
    }
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onPointer)
      document.removeEventListener('keydown', onKey)
    }
  }, [isOpen])

  return (
    <div className="flint-popover-wrap" ref={wrapRef}>
      <button type="button" className="flint-button flint-button-secondary"
        aria-expanded={isOpen} aria-controls={panelId} onClick={() => setOpen(!isOpen)}>
        {trigger ?? label}
      </button>
      {isOpen && (
        <div id={panelId} className="flint-popover-panel" data-align={align === 'end' ? 'end' : undefined} role="dialog" aria-label={label}>
          {children}
        </div>
      )}
    </div>
  )
}
