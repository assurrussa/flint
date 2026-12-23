import { isValidHexColor, normalizeHexColor } from '../shared/extraFields.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

export function ColorField({
  id, value, disabled, required, errorId, placeholder, onChange,
}: {
  id: string
  value: unknown
  disabled: boolean
  required?: boolean
  errorId?: string
  placeholder?: string
  onChange: (value: string) => void
}) {
  const { t } = useLocale()
  const str = typeof value === 'string' ? value : ''
  const pickerValue = isValidHexColor(str) ? normalizeHexColor(str) : '#000000'
  return (
    <div className="flint-color-field">
      <input type="color" className="flint-color-swatch-input" disabled={disabled}
        aria-label={t('Pick color')} value={pickerValue}
        onChange={e => onChange(normalizeHexColor(e.currentTarget.value))} />
      <input id={id} type="text" disabled={disabled} required={required}
        aria-invalid={errorId ? true : undefined}
        aria-describedby={errorId} placeholder={placeholder || '#1d56b5'}
        maxLength={7} value={str}
        onChange={e => onChange(normalizeHexColor(e.currentTarget.value))} />
    </div>
  )
}
