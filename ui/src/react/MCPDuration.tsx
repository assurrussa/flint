import { useId, useState } from 'react'

import { grantExpiry, grantPresets, type GrantLifetime } from '../shared/mcpSettings.ts'
import { useLocale } from './locale.ts'

export function MCPDuration({ policy }: { policy: GrantLifetime }) {
  const { t, language } = useLocale()
  const id = useId()
  const [value, setValue] = useState(String(policy.defaultDays))
  const expires = grantExpiry(value, policy, language)
  return <div className="flint-field">
    <label htmlFor={id}>{t('Access duration in days')}</label>
    <div className="flint-actions">
      <input id={id} type="number" name="days" required min="1" max={policy.maxDays} step="1"
        value={value} onChange={event => setValue(event.currentTarget.value)} />
      {grantPresets(policy).map(days => <button key={days} type="button" className="flint-button flint-button-secondary"
        aria-pressed={Number(value) === days} onClick={() => setValue(String(days))}>{days}</button>)}
    </div>
    <p className="flint-field-hint" aria-live="polite">{expires
      ? t('Expires {time}', { time: expires }) : t('Enter 1 to {max} days.', { max: policy.maxDays })}</p>
  </div>
}
