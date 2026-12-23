import { useEffect, useState } from 'react'
import { duplicateKeyValueKeys, objectToPairs, pairsToObject, type KeyValuePair } from '../shared/extraFields.ts'
import type { Field } from '../shared/contracts.ts'
import { useLocale } from './locale.ts'
import '../shared/extraFields.css'

export function KeyValueField({
  id, field, value, disabled, errorId, onChange,
}: {
  id: string
  field: Field
  value: unknown
  disabled: boolean
  errorId?: string
  onChange: (next: Record<string, string>) => void
}) {
  const { t } = useLocale()
  const cfg = field.keyValue
  const [rows, setRows] = useState<KeyValuePair[]>(() => objectToPairs(value))

  useEffect(() => {
    const incoming = objectToPairs(value)
    if (JSON.stringify(pairsToObject(rows)) !== JSON.stringify(pairsToObject(incoming))) {
      setRows(incoming)
    }
  }, [value])

  function commit(next: KeyValuePair[]) {
    setRows(next)
    onChange(pairsToObject(next))
  }

  function move(idx: number, delta: -1 | 1) {
    const target = idx + delta
    if (target < 0 || target >= rows.length) return
    const next = [...rows]
    const [entry] = next.splice(idx, 1)
    next.splice(target, 0, entry!)
    commit(next)
  }

  const duplicates = duplicateKeyValueKeys(rows)
  const canAdd = !disabled && (!cfg?.maxPairs || rows.length < cfg.maxPairs)

  return (
    <div id={id} className="flint-kv-editor" aria-describedby={errorId}>
      {rows.length > 0 && (
        <div className="flint-kv-header">
          <span>{cfg?.keyLabel ? t(cfg.keyLabel) : t('Key')}</span>
          <span>{cfg?.valueLabel ? t(cfg.valueLabel) : t('Value')}</span>
          <span />
        </div>
      )}
      {rows.map((row, idx) => {
        const isDup = duplicates.has(row.key.trim())
        return (
          <div key={idx} className="flint-kv-row">
            <input type="text" disabled={disabled} value={row.key}
              maxLength={cfg?.maxKeyLength || undefined}
              placeholder={cfg?.keyPlaceholder ? t(cfg.keyPlaceholder) : t('Key')}
              aria-label={`${cfg?.keyLabel || t('Key')} ${idx + 1}`}
              aria-invalid={isDup || undefined}
              data-duplicate={isDup ? '' : undefined}
              onChange={e => commit(rows.map((r, i) => i === idx ? { ...r, key: e.currentTarget.value } : r))} />
            <input type="text" disabled={disabled} value={row.value}
              maxLength={cfg?.maxValueLength || undefined}
              placeholder={cfg?.valuePlaceholder ? t(cfg.valuePlaceholder) : t('Value')}
              aria-label={`${cfg?.valueLabel || t('Value')} ${idx + 1}`}
              onChange={e => commit(rows.map((r, i) => i === idx ? { ...r, value: e.currentTarget.value } : r))} />
            <div className="flint-kv-actions">
              <button type="button" className="flint-icon-button" disabled={disabled || idx === 0}
                aria-label={t('Move up')} onClick={() => move(idx, -1)}>↑</button>
              <button type="button" className="flint-icon-button" disabled={disabled || idx + 1 === rows.length}
                aria-label={t('Move down')} onClick={() => move(idx, 1)}>↓</button>
              <button type="button" className="flint-button flint-button-secondary" disabled={disabled}
                aria-label={t('Remove')} onClick={() => commit(rows.filter((_, i) => i !== idx))}>×</button>
            </div>
          </div>
        )
      })}
      {duplicates.size > 0 && <p role="alert" className="flint-field-error">{t('Duplicate keys are not allowed.')}</p>}
      <div>
        <button type="button" className="flint-button flint-button-secondary" disabled={!canAdd}
          onClick={() => setRows([...rows, { key: '', value: '' }])}>
          + {t('Add pair')}
        </button>
      </div>
    </div>
  )
}
