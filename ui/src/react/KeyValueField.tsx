import { useEffect, useState } from 'react'
import { objectToPairs, pairsToObject, type KeyValuePair } from '../shared/extraFields.ts'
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
      {rows.map((row, idx) => (
        <div key={idx} className="flint-kv-row">
          <input type="text" disabled={disabled} value={row.key}
            maxLength={cfg?.maxKeyLength || undefined}
            placeholder={cfg?.keyPlaceholder ? t(cfg.keyPlaceholder) : t('Key')}
            aria-label={`${cfg?.keyLabel || t('Key')} ${idx + 1}`}
            onChange={e => commit(rows.map((r, i) => i === idx ? { ...r, key: e.currentTarget.value } : r))} />
          <input type="text" disabled={disabled} value={row.value}
            maxLength={cfg?.maxValueLength || undefined}
            placeholder={cfg?.valuePlaceholder ? t(cfg.valuePlaceholder) : t('Value')}
            aria-label={`${cfg?.valueLabel || t('Value')} ${idx + 1}`}
            onChange={e => commit(rows.map((r, i) => i === idx ? { ...r, value: e.currentTarget.value } : r))} />
          <button type="button" className="flint-button flint-button-secondary" disabled={disabled}
            aria-label={t('Remove')} onClick={() => commit(rows.filter((_, i) => i !== idx))}>×</button>
        </div>
      ))}
      <div>
        <button type="button" className="flint-button flint-button-secondary" disabled={!canAdd}
          onClick={() => setRows([...rows, { key: '', value: '' }])}>
          + {t('Add pair')}
        </button>
      </div>
    </div>
  )
}
