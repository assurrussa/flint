import { Fragment, useEffect, useId, useRef, useState } from 'react'
import type { DropdownMenuProps } from '../shared/primitives.ts'
import { Icon } from './Icon.tsx'
import '../shared/chart.css'

export function DropdownMenu({ label, icon, items, align = 'start' }: DropdownMenuProps) {
  const [open, setOpen] = useState(false)
  const wrapRef = useRef<HTMLDivElement>(null)
  const menuId = useId()

  useEffect(() => {
    if (!open) return
    function menuButtons() {
      return Array.from(wrapRef.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]:not(:disabled)') ?? [])
    }
    function onPointer(event: PointerEvent) {
      if (wrapRef.current && !wrapRef.current.contains(event.target as Node)) setOpen(false)
    }
    function onKey(event: KeyboardEvent) {
      if (event.defaultPrevented) return
      if (event.key === 'Escape') {
        setOpen(false)
        wrapRef.current?.querySelector<HTMLButtonElement>('button')?.focus()
        return
      }
      if (event.key === 'Tab') {
        setOpen(false)
        return
      }
      if (!['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(event.key)) return
      if (!wrapRef.current?.contains(document.activeElement)) return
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
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('pointerdown', onPointer)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  return (
    <div className="flint-popover-wrap" ref={wrapRef}>
      <button type="button" className="flint-button flint-button-secondary"
        aria-haspopup="menu" aria-expanded={open} aria-controls={menuId} onClick={() => setOpen(v => !v)}>
        {icon && <Icon name={icon} />}
        <span>{label}</span>
        <Icon name="down" />
      </button>
      {open && (
        <div id={menuId} className="flint-popover-panel flint-dropdown-menu" data-align={align === 'end' ? 'end' : undefined} role="menu">
          {items.map(item => (
            <Fragment key={item.key}>
              {item.separatorBefore && <div className="flint-dropdown-separator" role="separator" />}
              <button type="button" role="menuitem" className="flint-dropdown-item"
                disabled={item.disabled} data-tone={item.tone === 'danger' ? 'danger' : undefined}
                onClick={() => {
                  setOpen(false)
                  wrapRef.current?.querySelector<HTMLButtonElement>('button')?.focus()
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
