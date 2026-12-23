import { type ReactNode, useEffect, useId, useRef } from 'react'

import { attachFloatingPosition } from '../shared/popoverPosition.ts'
import type { RowActionsProps } from '../shared/primitives.ts'
import { Icon } from './Icon.tsx'

export type { RowActionsProps }

export function RowActions({ label, inline, children }: RowActionsProps & { children?: ReactNode }) {
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const popup = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (inline) return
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
  }, [inline])

  if (inline) return <>{children}</>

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
