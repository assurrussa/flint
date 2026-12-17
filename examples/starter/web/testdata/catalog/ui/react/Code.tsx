import { Input, type ReactFieldProps } from '@assurrussa/flint-react'

export default function Code({ id, field, value, onChange, disabled, invalid, errorId }: ReactFieldProps) {
  return <Input type="text" id={id} data-catalog-code="" disabled={disabled} autoComplete="off" spellCheck={false}
    aria-required={field.required} aria-invalid={invalid} aria-describedby={errorId}
    value={typeof value === 'string' ? value : ''} onChange={event => onChange(event.currentTarget.value.toUpperCase())} />
}
