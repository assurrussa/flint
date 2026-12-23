import {
  useId, useLayoutEffect, useRef, useState,
  type ButtonHTMLAttributes, type KeyboardEvent, type ReactNode,
} from 'react'

import { feedbackWithin } from '../shared/feedback.ts'
import type { IconName } from '../shared/icons.ts'
import { restoreFocus, type FocusTarget } from '../shared/writeState.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export interface PanelProps {
  title?: string
  padded?: boolean
  className?: string
  children?: ReactNode
}

export function Panel({ title, padded = true, className, children }: PanelProps) {
  const classes = ['flint-panel', padded && 'flint-section', className].filter(Boolean).join(' ')
  return (
    <section className={classes}>
      {title && <h2>{title}</h2>}
      {children}
    </section>
  )
}

export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: 'primary' | 'secondary' | 'danger'
  icon?: IconName
  loading?: boolean
}

export function Button({
  variant = 'primary',
  icon,
  loading = false,
  disabled,
  type = 'button',
  className,
  children,
  ...rest
}: ButtonProps) {
  const variantClass = variant === 'secondary' ? 'flint-button-secondary'
    : variant === 'danger' ? 'flint-button-danger' : ''
  const classes = ['flint-button', variantClass, className].filter(Boolean).join(' ')
  return (
    <button type={type} className={classes} disabled={disabled || loading} aria-busy={loading || undefined} {...rest}>
      {icon && <Icon name={icon} />}
      {children}
    </button>
  )
}

export type BadgeTone = 'neutral' | 'info' | 'warning' | 'success' | 'danger'

export interface BadgeProps {
  tone?: BadgeTone
  className?: string
  children: ReactNode
}

export function Badge({ tone = 'neutral', className, children }: BadgeProps) {
  const classes = ['flint-record-badge', className].filter(Boolean).join(' ')
  return <span className={classes} data-tone={tone !== 'neutral' ? tone : undefined}>{children}</span>
}

export type AlertTone = 'info' | 'warning' | 'error' | 'danger' | 'success'

export interface AlertProps {
  tone?: AlertTone
  title?: string
  role?: 'alert' | 'status'
  className?: string
  actions?: ReactNode
  children?: ReactNode
}

export function Alert({ tone = 'error', title, role, className, actions, children }: AlertProps) {
  const normalizedTone = tone === 'danger' ? 'error' : tone
  const ariaRole = role ?? (normalizedTone === 'error' || normalizedTone === 'warning' ? 'alert' : 'status')
  const classes = ['flint-alert', className].filter(Boolean).join(' ')
  return (
    <div role={ariaRole} className={classes} data-tone={normalizedTone !== 'error' ? normalizedTone : undefined}>
      {title && <strong className="flint-alert-title">{title}</strong>}
      <div>{children}</div>
      {actions && <div className="flint-actions">{actions}</div>}
    </div>
  )
}

export interface DialogSurfaceProps {
  open: boolean
  title: string
  size?: 'sm' | 'md' | 'lg' | 'xl' | 'full'
  closeLabel?: string
  onClose?: () => void
  focusFallback?: FocusTarget
  actions?: ReactNode
  children?: ReactNode
  className?: string
}

function DialogSurface({
  open,
  title,
  size = 'md',
  surface,
  closeLabel,
  onClose,
  focusFallback,
  actions,
  children,
  className,
}: DialogSurfaceProps & { surface: 'modal' | 'drawer' }) {
  const { t } = useLocale()
  const dialog = useRef<HTMLDialogElement>(null)
  const trigger = useRef<HTMLElement | null>(null)
  const fallback = useRef(focusFallback)
  const titleId = useId()

  const releaseFeedback = useRef<(() => void) | undefined>(undefined)

  useLayoutEffect(() => {
    fallback.current = focusFallback
    const el = dialog.current
    if (!el) return
    if (open) {
      if (!el.open) {
        trigger.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
        el.showModal()
      }
      releaseFeedback.current?.()
      releaseFeedback.current = feedbackWithin(el)
    } else if (el.open) {
      releaseFeedback.current?.()
      releaseFeedback.current = undefined
      el.close()
      restoreFocus(trigger.current, focusFallback)
      trigger.current = null
    }
  }, [open, focusFallback])

  // Changing a callback during editing must not close and reopen the dialog.
  useLayoutEffect(() => {
    const el = dialog.current
    return () => {
      releaseFeedback.current?.()
      releaseFeedback.current = undefined
      if (!el?.open) return
      el.close()
      restoreFocus(trigger.current, fallback.current)
    }
  }, [])

  const classes = ['flint-sdk-dialog', className].filter(Boolean).join(' ')
  const closeText = closeLabel ?? t('Close')

  return (
    <dialog
      ref={dialog}
      className={classes}
      data-surface={surface}
      data-size={size}
      aria-labelledby={titleId}
      onCancel={event => {
        event.preventDefault()
        onClose?.()
      }}
      onClick={event => {
        if (event.target === event.currentTarget) onClose?.()
      }}
    >
      <header className="flint-dialog-header">
        <h2 id={titleId}>{title}</h2>
        {onClose && (
          <button type="button" className="flint-icon-button" aria-label={closeText} title={closeText} onClick={onClose}>
            <Icon name="close" />
          </button>
        )}
      </header>
      <div className="flint-modal-body">{children}</div>
      {actions && <footer className="flint-sdk-dialog-footer">{actions}</footer>}
    </dialog>
  )
}

export function Modal(props: DialogSurfaceProps) {
  return <DialogSurface {...props} surface="modal" />
}

export function Drawer(props: DialogSurfaceProps) {
  return <DialogSurface {...props} surface="drawer" />
}

export interface TabItem {
  key: string
  label: string
  badge?: string | number
  disabled?: boolean
  content?: ReactNode
}

export interface TabsProps {
  items: readonly TabItem[]
  activeKey?: string
  defaultKey?: string
  label?: string
  onChange?: (key: string) => void
  className?: string
  children?: (active: TabItem) => ReactNode
}

export function Tabs({ items, activeKey, defaultKey, label, onChange, className, children }: TabsProps) {
  const baseId = useId()
  const [uncontrolled, setUncontrolled] = useState(() => defaultKey ?? items[0]?.key ?? '')
  const currentKey = activeKey ?? uncontrolled
  const activeItem = items.find(item => item.key === currentKey && !item.disabled)
    ?? items.find(item => !item.disabled)
    ?? items[0]
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([])

  function select(key: string) {
    if (activeKey === undefined) setUncontrolled(key)
    onChange?.(key)
  }

  function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    const enabled = items.map((item, idx) => ({ item, idx })).filter(({ item }) => !item.disabled)
    if (!enabled.length) return
    const currentPos = enabled.findIndex(({ item }) => item.key === activeItem?.key)
    let targetPos = -1
    if (event.key === 'ArrowRight') targetPos = (currentPos + 1) % enabled.length
    else if (event.key === 'ArrowLeft') targetPos = (currentPos - 1 + enabled.length) % enabled.length
    else if (event.key === 'Home') targetPos = 0
    else if (event.key === 'End') targetPos = enabled.length - 1
    if (targetPos < 0) return
    event.preventDefault()
    const target = enabled[targetPos]!
    select(target.item.key)
    tabRefs.current[target.idx]?.focus()
  }

  if (!items.length) return null

  return (
    <div className={className}>
      <div role="tablist" aria-label={label} className="flint-form-tabs" onKeyDown={handleKeyDown}>
        {items.map((item, index) => {
          const selected = item.key === activeItem?.key
          return (
            <button
              key={item.key}
              ref={el => { tabRefs.current[index] = el }}
              type="button"
              role="tab"
              id={`${baseId}-tab-${index}`}
              aria-controls={`${baseId}-panel-${index}`}
              aria-selected={selected}
              tabIndex={selected ? 0 : -1}
              disabled={item.disabled}
              onClick={() => select(item.key)}
            >
              {item.label}
              {item.badge !== undefined && <> <Badge>{item.badge}</Badge></>}
            </button>
          )
        })}
      </div>
      {items.map((item, index) => {
        const selected = item.key === activeItem?.key
        return (
          <div
            key={item.key}
            id={`${baseId}-panel-${index}`}
            role="tabpanel"
            aria-labelledby={`${baseId}-tab-${index}`}
            hidden={!selected}
            className="flint-tabpanel"
          >
            {selected && (children ? children(item) : item.content)}
          </div>
        )
      })}
    </div>
  )
}

export interface FormFieldProps {
  id?: string
  label: string
  hint?: string
  error?: string
  required?: boolean
  className?: string
  children: ReactNode
}

export function FormField({ id, label, hint, error, required, className, children }: FormFieldProps) {
  const generatedId = useId()
  const fieldId = id ?? generatedId
  const hintId = hint ? `${fieldId}-hint` : undefined
  const errorId = error ? `${fieldId}-error` : undefined
  const classes = ['flint-field', className].filter(Boolean).join(' ')
  return (
    <div className={classes} data-field-invalid={error ? '' : undefined} data-required={required ? '' : undefined}>
      <label id={`${fieldId}-label`} htmlFor={fieldId}>{label}</label>
      {children}
      {hint && <p id={hintId} className="flint-field-hint">{hint}</p>}
      {error && <p id={errorId} role="alert" className="flint-field-error">{error}</p>}
    </div>
  )
}
