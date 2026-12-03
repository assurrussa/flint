import { useId, useSyncExternalStore } from 'react'

import { currentAppearance, modes, type Mode } from '../shared/appearance.ts'

export function ModeSelect({ label }: { label: string }) {
  const id = useId()
  const state = useSyncExternalStore(currentAppearance.subscribe, currentAppearance.getState)
  return (
    <div className="flint-mode">
      <label htmlFor={id}>{label}</label>
      <select id={id} value={state.mode} disabled={state.savingMode}
              onChange={event => void currentAppearance.setMode(event.target.value as Mode)}>
        {Object.entries(modes).map(([value, name]) => <option key={value} value={value}>{name}</option>)}
      </select>
      {state.modeError && <p className="flint-field-error" role="status">{state.modeError}</p>}
    </div>
  )
}
