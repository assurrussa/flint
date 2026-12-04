import { useId, useSyncExternalStore } from 'react'

import { currentAppearance, modes, type Mode } from '../shared/appearance.ts'

import { useLocale } from './locale.ts'

export function ModeSelect({ label, url }: { label: string, url: string }) {
  const { t } = useLocale()
  const id = useId()
  const state = useSyncExternalStore(currentAppearance.subscribe, currentAppearance.getState)
  return (
    <div className="flint-mode">
      <label htmlFor={id}>{t(label)}</label>
      <select id={id} value={state.mode} disabled={state.savingMode}
              onChange={event => void currentAppearance.setMode(event.target.value as Mode, url)}>
        {Object.entries(modes).map(([value, name]) => <option key={value} value={value}>{t(name)}</option>)}
      </select>
      {state.modeError && <p className="flint-field-error" role="status">{t(state.modeError)}</p>}
    </div>
  )
}
