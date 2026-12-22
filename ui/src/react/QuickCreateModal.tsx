import { useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import type { FieldValue, QuickCreateForm, Values } from '../shared/contracts.ts'
import { notifyServer } from '../shared/feedback.ts'
import { localized, localizedTitle } from '../shared/locale.ts'
import { panelRequest } from '../shared/panelRequest.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { useLocale } from './locale.ts'

export interface QuickCreateModalProps {
  form: QuickCreateForm
  trigger?: HTMLElement | null
  onCreated: (created: { id: string; label: string }) => void
  onClose: () => void
}

export function QuickCreateModal({ form, trigger, onCreated, onClose }: QuickCreateModalProps) {
  const { language, t } = useLocale()
  const dialog = useRef<HTMLDialogElement>(null)
  const [values, setValues] = useState<Values>(() => {
    const init: Values = { ...(form.initialValues ?? {}) }
    for (const f of form.fields) {
      if (f.kind === 'boolean' && !f.nullable && !Object.hasOwn(init, f.key)) {
        init[f.key] = false
      }
    }
    return init
  })
  const [errors, setErrors] = useState<Record<string, string>>({})
  const [message, setMessage] = useState('')
  const [busy, setBusy] = useState(false)

  useLayoutEffect(() => {
    const element = dialog.current
    if (!element) return
    return openFormDialog(element, onClose, trigger ?? undefined)
  }, [onClose, trigger])

  function setValue(key: string, value: FieldValue) {
    setValues(prev => ({ ...prev, [key]: value }))
    setErrors(prev => {
      if (!Object.hasOwn(prev, key)) return prev
      const next = { ...prev }
      delete next[key]
      return next
    })
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault()
    event.stopPropagation()
    if (busy) return
    setBusy(true)
    setErrors({})
    setMessage('')
    try {
      const { response, data } = await panelRequest<{
        id?: string
        label?: string
        errors?: Record<string, string>
        message?: string
        notification?: unknown
      }>(form.submitUrl, { method: 'POST', body: { values } })
      if (response.ok && data?.id) {
        notifyServer(data.notification)
        onCreated({ id: data.id, label: data.label || data.id })
        return
      }
      if (data?.errors) setErrors(data.errors)
      setMessage(data?.message ?? t('The operation could not be completed.'))
    } catch {
      setMessage(t('The operation could not be completed.'))
    } finally {
      setBusy(false)
    }
  }

  const title = localizedTitle(language, form)

  return createPortal(
    <dialog
      ref={dialog}
      className="flint-editor-dialog"
      data-surface="modal"
      data-quick-create={form.resource}
      aria-labelledby="flint-quick-create-title"
    >
      <div className="flint-edit">
        <header className="flint-heading">
          <h1 id="flint-quick-create-title">{t('Create')} · {title}</h1>
        </header>
        <form className="flint-panel flint-form" onSubmit={e => void submit(e)}>
          {message && <p role="alert" className="flint-alert">{message}</p>}
          {form.fields.map(field => {
            const inputId = `flint-qc-${form.resource}-${field.key}`
            const err = errors[field.key]
            const val = values[field.key]
            const choices = form.choices?.[field.key]
            return (
              <div key={field.key} className="flint-field" data-field-invalid={err ? '' : undefined} data-required={field.required ? '' : undefined}>
                <label htmlFor={inputId}>{localized(language, field.label, field.labels)}</label>
                {choices ? (
                  <select
                    id={inputId}
                    value={val == null ? '' : String(val)}
                    disabled={busy}
                    required={field.required}
                    aria-invalid={!!err}
                    onChange={e => setValue(field.key, e.currentTarget.value === '' && field.nullable ? null : e.currentTarget.value)}
                  >
                    <option value="">{t('Choose an option')}</option>
                    {choices.map(c => <option key={c.value} value={c.value}>{c.label}</option>)}
                  </select>
                ) : field.kind === 'boolean' ? (
                  <input
                    id={inputId}
                    type="checkbox"
                    checked={val === true}
                    disabled={busy}
                    onChange={e => setValue(field.key, e.currentTarget.checked)}
                  />
                ) : field.kind === 'date' ? (
                  <input
                    id={inputId}
                    type="date"
                    value={typeof val === 'string' ? val : ''}
                    disabled={busy}
                    required={field.required}
                    aria-invalid={!!err}
                    onChange={e => setValue(field.key, e.currentTarget.value === '' && field.nullable ? null : e.currentTarget.value)}
                  />
                ) : field.kind === 'textarea' ? (
                  <textarea
                    id={inputId}
                    value={val == null ? '' : String(val)}
                    disabled={busy}
                    required={field.required}
                    aria-invalid={!!err}
                    onChange={e => setValue(field.key, e.currentTarget.value)}
                  />
                ) : (
                  <input
                    id={inputId}
                    type="text"
                    inputMode={field.kind === 'integer' ? 'numeric' : field.kind === 'decimal' || field.kind === 'float' ? 'decimal' : undefined}
                    value={val == null ? '' : String(val)}
                    disabled={busy}
                    required={field.required}
                    aria-invalid={!!err}
                    onChange={e => setValue(field.key, e.currentTarget.value === '' && field.nullable ? null : e.currentTarget.value)}
                  />
                )}
                {err && <p className="flint-field-error">{err}</p>}
              </div>
            )
          })}
          <footer className="flint-actions flint-editor-actions">
            <button type="button" className="flint-button flint-button-secondary" disabled={busy} onClick={onClose}>
              {t('Cancel')}
            </button>
            <button type="submit" className="flint-button" disabled={busy}>
              {t('Create')}
            </button>
          </footer>
        </form>
      </div>
    </dialog>,
    document.body,
  )
}
