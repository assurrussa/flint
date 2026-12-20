import { lazy, Suspense, useId } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import { currentLocale } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import { ModeSelect } from './ModeSelect.tsx'

export function ThemeSetting({ themeUrl }: ShellProps) {
  return themeUrl ? <ModeSelect label="Personal color mode" url={themeUrl} /> : null
}

export function LocaleSetting({ localeUrl, locales }: ShellProps) {
  const id = useId()
  const { language, saving, error, locales: activeLocales, t } = useLocale()
  if (!localeUrl) return null
  const options = locales?.length ? locales : activeLocales

  return (
    <div className="flint-mode">
      <label htmlFor={id}>{t('Interface language')}</label>
      <select id={id} value={language} disabled={saving}
              onChange={event => void currentLocale.save(localeUrl, event.target.value)}>
        {options.map(option => (
          <option key={option.code} value={option.code} lang={option.code}>{option.label}</option>
        ))}
      </select>
      {error && <p className="flint-field-error" role="status">{t(error)}</p>}
    </div>
  )
}

const AppearanceEditor = lazy(() => import('./AppearanceSetting.tsx'))

export function AppearanceSetting() {
  return <Suspense fallback={null}><AppearanceEditor /></Suspense>
}
