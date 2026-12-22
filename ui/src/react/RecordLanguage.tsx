import { useLocale } from './locale.ts'

export function RecordLanguage({ locales, value, onChange, disabled }: {
  locales: string[]
  value?: string
  onChange: (locale: string) => void
  disabled?: boolean
}) {
  const { t } = useLocale()
  if (locales.length < 2) return null
  return <label className="flint-record-language">{t('Record language')}
    <select className="flint-select" value={value} onChange={event => onChange(event.currentTarget.value)} disabled={disabled}>
      {locales.map(code => <option key={code} value={code}>{code.toUpperCase()}</option>)}
    </select>
  </label>
}
