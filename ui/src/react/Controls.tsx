import { useId, useState, type ComponentPropsWithRef, type ReactNode } from 'react'
import type { IconName } from '../shared/icons.ts'
import { Icon } from './Icon.tsx'

export function IconButton({ icon, label, type = 'button', className, ...props }:
  Omit<ComponentPropsWithRef<'button'>, 'children'> & { icon: IconName, label: string }) {
  return <button type={type} title={label} {...props} aria-label={label} className={['flint-icon-button', className].filter(Boolean).join(' ')}>
    <Icon name={icon} />
  </button>
}

export function Input({ className, ...props }: ComponentPropsWithRef<'input'>) {
  return <input {...props} className={['flint-input', className].filter(Boolean).join(' ')} />
}

export function Select({ className, ...props }: ComponentPropsWithRef<'select'>) {
  return <select {...props} className={['flint-select', className].filter(Boolean).join(' ')} />
}

export function Checkbox({ children, ...props }: Omit<ComponentPropsWithRef<'input'>, 'type'>) {
  return <label className="flint-checkbox"><input {...props} type="checkbox" />{children}</label>
}

export function Tooltip({ text, children }: { text: string, children: (id: string) => ReactNode }) {
  const id = useId()
  const [dismissed, setDismissed] = useState(false)
  return <span className="flint-tooltip" onPointerEnter={() => setDismissed(false)} onFocus={() => setDismissed(false)}
    onKeyDown={event => {
      if (event.key === 'Escape' && !dismissed) {
        event.stopPropagation()
        setDismissed(true)
      }
    }}>
    {children(id)}
    <span id={id} role="tooltip" hidden={dismissed}>{text}</span>
  </span>
}
