import { useEffect, useState } from 'react'
import type { ShellProps } from '../shared/contracts.ts'
import { designLabels, displayChoices, readDisplay, saveDisplay, watchDisplay, type Display } from '../shared/display.ts'
import { useLocale } from './locale.ts'

export function DisplaySetting(props: ShellProps) {
  const { t } = useLocale()
  const [prefs, setPrefs] = useState(() => readDisplay(props))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    const update = () => setPrefs(readDisplay(props))
    update()
    setError('')
    return watchDisplay(update)
  }, [props.workspace])
  async function save(next: Display) {
    setBusy(true)
    setError('')
    try { await saveDisplay(props, next) }
    catch (e) { setError(e instanceof Error ? e.message : t('Could not save settings.')) }
    finally { setBusy(false) }
  }
  if (!props.workspace?.url) return null
  return <fieldset className="flint-display" disabled={busy}>
    <legend>{t('My display')}</legend>
    <div className="flint-display-options">
      {(['textSize', 'density'] as const).map(k => <label className="flint-field" key={k}>
        {t(designLabels[k])}
        <select value={prefs[k] ?? ''} onChange={e => void save({ ...prefs, [k]: e.target.value || undefined })}>
          <option value="">{t('Project default')}</option>
          {Object.entries(displayChoices[k]).map(([key, name]) => <option key={key} value={key}>{t(name)}</option>)}
        </select>
      </label>)}
    </div>
    <button type="button" className="flint-color-reset" disabled={!prefs.textSize && !prefs.density}
      onClick={() => void save({})}>{t('Use project defaults')}</button>
    {error && <p role="alert" className="flint-field-error">{error}</p>}
  </fieldset>
}
