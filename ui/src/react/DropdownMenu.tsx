import { Fragment, useEffect, useId, useLayoutEffect, useRef, useState, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent } from 'react'
import { attachFloatingPosition, supportsAnchorPosition, supportsPopoverApi } from '../shared/popoverPosition.ts'
import type { DropdownMenuProps } from '../shared/primitives.ts'
import { Icon } from './Icon.tsx'
import '../shared/chart.css'

function anchorIdent(raw: string) {
  return '--flint-menu-' + raw.replace(/[^a-zA-Z0-9_-]/g, '')
}

export function DropdownMenu({ label, icon, items, align = 'start' }: DropdownMenuProps) {
  const [open, setOpen] = useState(false)
  const pendingFocus = useRef<'first' | 'last' | null>(null)
  const wrapRef = useRef<HTMLDivElement>(null)
  const triggerRef = useRef<HTMLButtonElement>(null)
  const menuRef = useRef<HTMLDivElement>(null)
  const menuId = useId()
  const anchor = anchorIdent(menuId)

  function menuButtons() {
    return Array.from(menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)') ?? [])
  }

  useLayoutEffect(() => {
    const menu = menuRef.current
    if (!open || !menu) return
    if (supportsPopoverApi(menu)) {
      try { if (!menu.matches(':popover-open')) menu.showPopover() } catch { /* fallback */ }
    }
    if (pendingFocus.current) {
      const buttons = menuButtons()
      const target = pendingFocus.current === 'last' ? buttons[buttons.length - 1] : buttons[0]
      target?.focus()
      pendingFocus.current = null
    }
    return () => {
      if (supportsPopoverApi(menu)) {
        try { if (menu.matches(':popover-open')) menu.hidePopover() } catch { /* ignore */ }
      }
    }
  }, [open])

  useLayoutEffect(() => {
    const menu = menuRef.current
    if (!open || !menu) return
    return attachFloatingPosition(triggerRef.current, menu, align)
  }, [open, align])

  useEffect(() => {
    if (!open) return
    function onPointer(event: PointerEvent) {
      const target = event.target as Node
      if (wrapRef.current && !wrapRef.current.contains(target) && !menuRef.current?.contains(target)) setOpen(false)
    }
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented) return
      if (event.key === 'Escape') {
        event.preventDefault()
        event.stopPropagation()
        setOpen(false)
        triggerRef.current?.focus()
        return
      }
      if (event.key === 'Tab') {
        setOpen(false)
        return
      }
      if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
      const inside = wrapRef.current?.contains(document.activeElement) || menuRef.current?.contains(document.activeElement)
      if (!inside) return
      const buttons = menuButtons()
      if (!buttons.length) return
      event.preventDefault()
      const idx = buttons.indexOf(document.activeElement as HTMLButtonElement)
      if (event.key === 'Home') buttons[0]!.focus()
      else if (event.key === 'End') buttons[buttons.length - 1]!.focus()
      else if (event.key === 'ArrowDown') buttons[(idx + 1) % buttons.length]!.focus()
      else if (event.key === 'ArrowUp') buttons[(idx <= 0 ? buttons.length : idx) - 1]!.focus()
    }
    document.addEventListener('pointerdown', onPointer)
    document.addEventListener('keydown', onKey, true)
    return () => {
      document.removeEventListener('pointerdown', onPointer)
      document.removeEventListener('keydown', onKey, true)
    }
  }, [open])

  function onTriggerKeyDown(event: ReactKeyboardEvent<HTMLButtonElement>) {
    if (open) return
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      pendingFocus.current = event.key === 'ArrowUp' ? 'last' : 'first'
      setOpen(true)
    }
  }

  const useAnchor = supportsAnchorPosition()
  const triggerStyle = useAnchor ? ({ anchorName: anchor } as unknown as CSSProperties) : undefined
  const menuStyle = useAnchor ? ({ positionAnchor: anchor } as unknown as CSSProperties) : undefined

  return (
    <div className="flint-popover-wrap" ref={wrapRef}>
      <button ref={triggerRef} type="button" className="flint-button flint-button-secondary" style={triggerStyle}
        aria-haspopup="menu" aria-expanded={open} aria-controls={menuId}
        onKeyDown={onTriggerKeyDown} onClick={() => setOpen(v => !v)}>
        {icon && <Icon name={icon} />}
        <span>{label}</span>
        <Icon name="down" />
      </button>
      {open && (
        <div ref={menuRef} id={menuId} popover="manual" style={menuStyle}
          className="flint-popover-panel flint-dropdown-menu" data-align={align === 'end' ? 'end' : undefined} role="menu">
          {items.map(item => (
            <Fragment key={item.key}>
              {item.separatorBefore && <div className="flint-dropdown-separator" role="separator" />}
              <button type="button" role="menuitem" className="flint-dropdown-item"
                disabled={item.disabled} data-tone={item.tone === 'danger' ? 'danger' : undefined}
                onClick={() => {
                  setOpen(false)
                  triggerRef.current?.focus()
                  item.onSelect?.()
                }}>
                {item.icon && <Icon name={item.icon} />}
                <span>{item.label}</span>
              </button>
            </Fragment>
          ))}
        </div>
      )}
    </div>
  )
}
