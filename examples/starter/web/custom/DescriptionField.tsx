import type { ReactFieldProps } from '@assurrussa/flint-react'

export default function DescriptionField({ id, value, onChange, disabled, invalid, errorId }: ReactFieldProps) {
  return <textarea id={id} value={String(value ?? '')} onChange={event => onChange(event.currentTarget.value)}
    disabled={disabled} aria-invalid={invalid} aria-describedby={errorId} data-testid="demo-description"
    style={{ backgroundColor: 'var(--flint-input-background)', color: 'var(--flint-ink)' }} />
}
