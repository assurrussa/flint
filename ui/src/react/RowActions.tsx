import { type ReactNode, useEffect, useId, useRef } from 'react'

import { attachFloatingPosition } from '../shared/popoverPosition.ts'
import { Icon } from './Icon.tsx'

export function RowActions({ label, children }: { label: string, children: ReactNode }) {
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const popup = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const el = popup.current
    if (!el) return
    let detach: (() => void) | undefined
    function onToggle(event: Event) {
      const state = (event as ToggleEvent).newState
      detach?.()
      detach = state === 'open' ? attachFloatingPosition(trigger.current, el, 'end') : undefined
    }
    el.addEventListener('toggle', onToggle)
    return () => {
      el.removeEventListener('toggle', onToggle)
      detach?.()
    }
  }, [])

  return <>
      <button ref={trigger} type="button" className="flint-list-action" popoverTarget={id} aria-label={label} title={label}>
        <Icon name="more" />
      </button>
    <div className="flint-list-popover" id={id} ref={popup} popover="auto" aria-label={label} role="group"
         onClickCapture={event => {
           if (event.target instanceof Element && event.target.closest('button:not(:disabled), a')) popup.current?.hidePopover()
         }}>
      {children}
    </div>
  </>
}
