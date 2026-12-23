import type { Field, FieldValue } from '../shared/contracts.ts'
import {
  coerceRepeaterSubfieldValue, createEmptyRepeaterItem, isValidHexColor, normalizeRepeaterItems, type RepeaterItem,
} from '../shared/extraFields.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

export function JSONRepeaterField({
  id, field, value, disabled, errorId, onChange,
}: {
  id: string
  field: Field
  value: unknown
  disabled: boolean
  errorId?: string
  onChange: (next: RepeaterItem[]) => void
}) {
  const { language, t } = useLocale()
  const cfg = field.jsonRepeater
  const subfields = cfg?.fields ?? []
  const items = normalizeRepeaterItems(value)
  const maxItems = cfg?.maxItems || field.maxItems || 0
  const minItems = cfg?.minItems || field.minItems || 0
  const canAdd = !disabled && (!maxItems || items.length < maxItems)

  function updateCell(rowIdx: number, key: string, nextVal: FieldValue) {
    onChange(items.map((item, idx) => idx === rowIdx ? { ...item, [key]: nextVal } : item))
  }

  function move(rowIdx: number, delta: -1 | 1) {
    const target = rowIdx + delta
    if (target < 0 || target >= items.length) return
    const next = [...items]
    const [entry] = next.splice(rowIdx, 1)
    next.splice(target, 0, entry!)
    onChange(next)
  }

  return (
    <div id={id} className="flint-json-repeater" aria-describedby={errorId}>
      {items.map((item, rowIdx) => (
        <div key={rowIdx} className="flint-json-repeater-card">
          <div className="flint-json-repeater-head">
            <span>#{rowIdx + 1}</span>
            <div className="flint-json-repeater-actions">
              {cfg?.reorderable && (
                <>
                  <button type="button" className="flint-icon-button" disabled={disabled || rowIdx === 0}
                    aria-label={t('Move up')} onClick={() => move(rowIdx, -1)}>↑</button>
                  <button type="button" className="flint-icon-button" disabled={disabled || rowIdx + 1 === items.length}
                    aria-label={t('Move down')} onClick={() => move(rowIdx, 1)}>↓</button>
                </>
              )}
              <button type="button" className="flint-button flint-button-secondary"
                disabled={disabled || (minItems > 0 && items.length <= minItems)}
                onClick={() => onChange(items.filter((_, idx) => idx !== rowIdx))}>
                {t('Remove')}
              </button>
            </div>
          </div>
          <div className="flint-json-repeater-grid">
            {subfields.map(sf => {
              const subId = `${id}-${rowIdx}-${sf.key}`
              const sfLabel = localized(language, sf.label, sf.labels)
              const cellVal = item[sf.key]
              const choices = cfg?.choices?.[sf.key]
              const colorVal = typeof cellVal === 'string' && isValidHexColor(cellVal) ? cellVal : '#000000'
              return (
                <div key={sf.key} className="flint-field">
                  <label htmlFor={subId}>{sfLabel}</label>
                  {sf.kind === 'boolean' ? (
                    <input id={subId} type="checkbox" disabled={disabled} checked={cellVal === true}
                      onChange={e => updateCell(rowIdx, sf.key, e.currentTarget.checked)} />
                  ) : sf.kind === 'select' && choices ? (
                    <select id={subId} disabled={disabled} required={sf.required} value={cellVal == null ? '' : String(cellVal)}
                      onChange={e => updateCell(rowIdx, sf.key, e.currentTarget.value)}>
                      <option value="">{t('Choose an option')}</option>
                      {choices.map(c => <option key={c.value} value={c.value}>{c.label}</option>)}
                    </select>
                  ) : sf.kind === 'textarea' ? (
                    <textarea id={subId} disabled={disabled} required={sf.required} value={cellVal == null ? '' : String(cellVal)}
                      onChange={e => updateCell(rowIdx, sf.key, e.currentTarget.value)} />
                  ) : (
                    <input id={subId} type={sf.kind === 'date' ? 'date' : sf.kind === 'color' ? 'color' : 'text'}
                      inputMode={sf.kind === 'integer' ? 'numeric' : sf.kind === 'decimal' || sf.kind === 'float' ? 'decimal' : undefined}
                      disabled={disabled} required={sf.required}
                      value={sf.kind === 'color' ? colorVal : cellVal == null ? '' : String(cellVal)}
                      onChange={e => updateCell(rowIdx, sf.key, coerceRepeaterSubfieldValue(sf.kind, e.currentTarget.value))}
                      onBlur={sf.kind === 'integer' || sf.kind === 'float'
                        ? e => updateCell(rowIdx, sf.key, coerceRepeaterSubfieldValue(sf.kind, e.currentTarget.value, true))
                        : undefined} />
                  )}
                </div>
              )
            })}
          </div>
        </div>
      ))}
      <div>
        <button type="button" className="flint-button flint-button-secondary" disabled={!canAdd}
          onClick={() => onChange([...items, createEmptyRepeaterItem(subfields)])}>
          + {cfg?.addLabel ? t(cfg.addLabel) : t('Add item')}
        </button>
      </div>
    </div>
  )
}
