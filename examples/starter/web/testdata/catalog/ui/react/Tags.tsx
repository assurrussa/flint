import type { ReactFieldProps } from '@assurrussa/flint-react'

export default function Tags({ id, field, value, choices, onChange, disabled, invalid, errorId }: ReactFieldProps) {
  const selected = Array.isArray(value) ? value.filter((item): item is string => typeof item === 'string') : []
  return <select multiple id={id} data-catalog-tags={Array.isArray(value) ? 'list' : 'none'} disabled={disabled} value={selected}
    aria-required={field.required} aria-invalid={invalid} aria-describedby={errorId}
    onChange={event => onChange(Array.from(event.currentTarget.selectedOptions, option => option.value))}>
    {choices?.map(choice =>
      <option key={choice.value} value={choice.value} disabled={choice.disabled}>{choice.label}</option>)}
  </select>
}
