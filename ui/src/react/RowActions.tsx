import { type ReactNode, useId, useRef } from 'react'

import { Icon } from './Icon.tsx'

export function RowActions({ label, children }: { label: string, children: ReactNode }) {
  const id = useId()
  const popup = useRef<HTMLDivElement>(null)
  return <>
    <div className="flint-list-actions">
      <button type="button" className="flint-list-action" popoverTarget={id} aria-label={label} title={label}>
        <Icon name="more" />
      </button>
    </div>
    <div className="flint-list-popover" id={id} ref={popup} popover="auto" aria-label={label} role="group"
         onClickCapture={event => {
           if (event.target instanceof Element && event.target.closest('button:not(:disabled), a')) popup.current?.hidePopover()
         }}>
      {children}
    </div>
  </>
}
