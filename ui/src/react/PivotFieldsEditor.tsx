import type { Field, FieldChoice, FieldValue } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

export interface PivotFieldsEditorProps {
  id: string
  fieldKey: string
  pivotFields: Field[]
  selectedIds: string[]
  choices?: readonly FieldChoice[]
  pivotChoices?: Record<string, FieldChoice[]>
  values?: Record<string, Record<string, FieldValue>>
  errors?: Record<string, string>
  disabled?: boolean
  onChange: (itemId: string, pivotKey: string, value: FieldValue) => void
}

export function PivotFieldsEditor({
  id,
  fieldKey,
  pivotFields,
  selectedIds,
  choices,
  pivotChoices,
  values,
  errors,
  disabled,
  onChange,
}: PivotFieldsEditorProps) {
  const { language, t } = useLocale()
  if (!selectedIds.length || !pivotFields.length) return null

  const labelById = new Map<string, string>()
  for (const choice of choices ?? []) {
    labelById.set(choice.value, choice.label)
  }

  return (
    <div className="flint-pivot-table" data-pivot-editor={fieldKey}>
      {selectedIds.map(itemId => {
        const rowValues = values?.[itemId] ?? {}
        const title = labelById.get(itemId) ?? `#${itemId}`
        return (
          <div key={itemId} className="flint-pivot-row" data-pivot-item={itemId}>
            <div className="flint-pivot-row-title">{title}</div>
            <div className="flint-pivot-fields">
              {pivotFields.map(pf => {
                const inputId = `${id}-pivot-${itemId}-${pf.key}`
                const errKey = `${fieldKey}.${itemId}.${pf.key}`
                const err = errors?.[errKey]
                const errId = err ? `${inputId}-error` : undefined
                const val = rowValues[pf.key]
                const pfLabel = localized(language, pf.label, pf.labels)
                const pfChoices = pivotChoices?.[`${fieldKey}.${pf.key}`] ?? pivotChoices?.[pf.key]
                return (
                  <div key={pf.key} className="flint-field" data-field-invalid={err ? '' : undefined} data-required={pf.required ? '' : undefined}>
                    <label htmlFor={inputId}>{pfLabel}</label>
                    {pf.kind === 'boolean' ? (
                      <input
                        id={inputId}
                        type="checkbox"
                        checked={val === true}
                        disabled={disabled}
                        aria-invalid={!!err || undefined}
                        aria-describedby={errId}
                        onChange={e => onChange(itemId, pf.key, e.currentTarget.checked)}
                      />
                    ) : pf.kind === 'select' && pfChoices ? (
                      <select
                        id={inputId}
                        value={val == null ? '' : String(val)}
                        disabled={disabled}
                        required={pf.required}
                        aria-invalid={!!err}
                        aria-describedby={errId}
                        onChange={e => onChange(itemId, pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)}
                      >
                        <option value="">{t('Choose an option')}</option>
                        {pfChoices.map(c => (
                          <option key={c.value} value={c.value}>{c.label}</option>
                        ))}
                      </select>
                    ) : pf.kind === 'date' ? (
                      <input
                        id={inputId}
                        type="date"
                        value={typeof val === 'string' ? val : ''}
                        disabled={disabled}
                        required={pf.required}
                        aria-invalid={!!err}
                        aria-describedby={errId}
                        onChange={e => onChange(itemId, pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)}
                      />
                    ) : pf.kind === 'textarea' ? (
                      <textarea
                        id={inputId}
                        rows={2}
                        value={val == null ? '' : String(val)}
                        disabled={disabled}
                        required={pf.required}
                        aria-invalid={!!err}
                        aria-describedby={errId}
                        onChange={e => onChange(itemId, pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)}
                      />
                    ) : (
                      <input
                        id={inputId}
                        type="text"
                        inputMode={pf.kind === 'integer' ? 'numeric' : undefined}
                        value={val == null ? '' : String(val)}
                        disabled={disabled}
                        required={pf.required}
                        aria-invalid={!!err}
                        aria-describedby={errId}
                        onChange={e => onChange(itemId, pf.key, e.currentTarget.value === '' && pf.nullable ? null : e.currentTarget.value)}
                      />
                    )}
                    {err && <p id={errId} className="flint-field-error">{err}</p>}
                  </div>
                )
              })}
            </div>
          </div>
        )
      })}
    </div>
  )
}
