import { useEffect, useRef, useState, useId, type ReactNode } from 'react'

import { formControls, type FormProps, type FormValue, type SelectionFormProps } from '../contract.ts'
import { acceptText } from '../length.ts'
import { formTooltips } from '../tooltips.ts'
import '../form.css'

export { Wizard } from './Wizard.tsx'
export type { WizardAction, WizardProps, WizardStep } from '../wizard.ts'
export type { FormField, FormProps, FormValue, FormValues, SelectionField, SelectionFormProps, SelectionValues } from '../contract.ts'

interface ReactSelectionFormProps extends SelectionFormProps {
  onSelection?: (key: string, values: string[]) => void
  onKeyValue?: (key: string, value: Record<string, string>) => void
  renderSelection?: (field: ReturnType<typeof formControls>[number]) => ReactNode
  onChange: (key: string, value: FormValue) => void
  onSubmit: () => void
  children?: ReactNode
}

interface ReactFormProps extends FormProps {
  onChange: (key: string, value: FormValue) => void
  onSubmit: () => void
  children?: ReactNode
}

export function Form(props: ReactFormProps) {
  return <SelectionForm {...props} />
}

export function SelectionForm(props: ReactSelectionFormProps) {
  const form = useRef<HTMLFormElement>(null)
  useEffect(() => form.current ? formTooltips(form.current) : undefined, [])
  const [rejected, setRejected] = useState<string>()
  const fields = formControls(props, useId(), rejected)
  function edit(field: typeof fields[number], input: HTMLInputElement | HTMLTextAreaElement) {
    const accepted = acceptText(field, field.value, input)
    setRejected(accepted ? undefined : field.key)
    if (accepted) props.onChange(field.key, input.value)
  }
  return (
    <form ref={form} className="flint-standalone-form" noValidate onSubmit={event => {
      event.preventDefault()
      if (!props.disabled && !fields.some(f => !f.readOnly && f.limit?.over)) props.onSubmit()
    }}>
      {fields.map(({ key, id, limit, tooltip, placeholder, label, kind, attrs, inputType, step, checked, value, blank, unavailable, options, hint, readOnly, error, selected, entries }, index) => (
        <div key={key} className="flint-field" data-field-invalid={error ? '' : undefined}>
          {kind === 'checkbox' ? (
            <label className="flint-checkbox">
              <input {...attrs} type="checkbox" checked={checked} onChange={event => props.onChange(key, event.currentTarget.checked)} />
              {label}
            </label>
          ) : <>
            <label htmlFor={id}>{label}</label>
            {kind === 'textarea' ? (
              <textarea {...attrs} rows={7} value={value} readOnly={readOnly} onChange={event => {
                edit(fields[index], event.currentTarget)
              }} />
            ) : kind === 'multiselect' ? props.renderSelection?.(fields[index]) ?? (
              <select {...attrs} multiple value={selected}
                onChange={event => props.onSelection?.(key, Array.from(event.currentTarget.selectedOptions, option => option.value))}>
                {options.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
              </select>
            ) : kind === 'tags' ? (
              <input {...attrs} type="text" readOnly={readOnly} value={selected.join(', ')}
                onChange={event => props.onSelection?.(key, event.currentTarget.value.split(',').map(item => item.trim()).filter(Boolean))} />
            ) : kind === 'keyvalue' ? (
              <textarea {...attrs} rows={4} readOnly={readOnly}
                value={entries.map(item => `${item.key}=${item.value}`).join('\n')}
                onChange={event => {
                  const next: Record<string, string> = {}
                  for (const line of event.currentTarget.value.split('\n')) {
                    const sep = line.indexOf('=')
                    if (sep > 0) next[line.slice(0, sep).trim()] = line.slice(sep + 1).trim()
                  }
                  props.onKeyValue?.(key, next)
                }} />
            ) : kind === 'select' ? (
              <select {...attrs} value={value} onChange={event => {
                props.onChange(key, event.currentTarget.value)
              }}>
                {blank && <option value="">{placeholder || '—'}</option>}
                {unavailable && <option value={value} disabled>{value}</option>}
                {options.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
              </select>
            ) : (
              <input {...attrs} type={inputType} step={step} readOnly={readOnly} value={value} onChange={event => {
                edit(fields[index], event.currentTarget)
              }} />
            )}
          </>}
          {limit?.visible && <small className="flint-length" id={id + '-limit'} data-over={limit.over || rejected === key || undefined} aria-live="polite">{limit.label}</small>}
          {tooltip && <span role="tooltip" hidden id={id + '-tip'}>{tooltip}</span>}
          {hint && <p className="flint-field-hint" id={id + '-hint'}>{hint}</p>}
          {error && <p className="flint-field-error" id={id + '-error'}>{error}</p>}
        </div>
      ))}
      {props.children}
    </form>
  )
}
