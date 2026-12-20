import { useId, type ReactNode } from 'react'

import { formControls, type FormProps, type FormValue } from '../contract.ts'
import '../form.css'

export { Wizard } from './Wizard.tsx'
export type { WizardAction, WizardProps, WizardStep } from '../wizard.ts'
export type { FormField, FormProps, FormValue, FormValues } from '../contract.ts'

interface ReactFormProps extends FormProps {
  onChange: (key: string, value: FormValue) => void
  onSubmit: () => void
  children?: ReactNode
}

export function Form(props: ReactFormProps) {
  const fields = formControls(props, useId())
  return (
    <form className="flint-standalone-form" noValidate onSubmit={event => {
      event.preventDefault()
      if (!props.disabled) props.onSubmit()
    }}>
      {fields.map(({ key, id, label, kind, attrs, inputType, step, checked, value, blank, unavailable, options, hint, readOnly, error }) => (
        <div key={key} className="flint-field" data-field-invalid={error ? '' : undefined}>
          {kind === 'checkbox' ? (
            <label className="flint-checkbox">
              <input {...attrs} type="checkbox" checked={checked} onChange={event => props.onChange(key, event.currentTarget.checked)} />
              {label}
            </label>
          ) : <>
            <label htmlFor={id}>{label}</label>
            {kind === 'textarea' ? (
              <textarea {...attrs} rows={7} value={value} readOnly={readOnly} onChange={event => props.onChange(key, event.currentTarget.value)} />
            ) : kind === 'select' ? (
              <select {...attrs} value={value} onChange={event => props.onChange(key, event.currentTarget.value)}>
                {blank && <option value="">—</option>}
                {unavailable && <option value={value} disabled>{value}</option>}
                {options.map(choice => <option key={choice.value} value={choice.value}>{choice.label}</option>)}
              </select>
            ) : (
              <input {...attrs} type={inputType} step={step} readOnly={readOnly} value={value} onChange={event => props.onChange(key, event.currentTarget.value)} />
            )}
          </>}
          {hint && <p className="flint-field-hint" id={id + '-hint'}>{hint}</p>}
          {error && <p className="flint-field-error" id={id + '-error'}>{error}</p>}
        </div>
      ))}
      {props.children}
    </form>
  )
}
