import { backgroundIntensity, fills, selectBackground, type Fill, type PreviewMode, type ProjectAppearance, type ProjectEditor } from '../shared/appearance.ts'
import { designChoices, designLabels, presets, surfaces, type Surface } from '../shared/display.ts'
import { useLocale } from './locale.ts'

export function SurfaceControls({ draft, editor, mode }: { draft: ProjectAppearance, editor: ProjectEditor, mode: PreviewMode }) {
  const { t } = useLocale()
  return <div className="flint-surface-options">
    {(Object.keys(surfaces) as Surface[]).map(area => {
      const value = draft.design?.[mode]?.[area]
      const title = t(surfaces[area])
      const intensity = value && backgroundIntensity(value, mode)
      return <div className="flint-surface-control" key={area}>
        <label className="flint-field">{title}
          <select value={value?.fill ?? 'palette'} onChange={event =>
            editor.setSurface(mode, area, selectBackground(draft, mode, event.target.value as Fill, area))}>
            {Object.entries(fills).map(([k, label]) => <option key={k} value={k}>{t(label)}</option>)}
          </select>
        </label>
        {value && value.fill !== 'palette' && <div className="flint-surface-stops">
          {(['start', 'end'] as const).map(stop => (stop === 'start' || value.fill === 'gradient') &&
            <input type="color" key={stop} value={value[stop]} aria-label={title + ' · ' + t(stop === 'start' ? 'Start color' : 'End color')}
              onChange={e => editor.setSurface(mode, area, { ...value, [stop]: e.target.value.toUpperCase() })} />)}
          <input type="range" min="0" max="100" value={intensity} aria-label={title + ' · ' + t('Intensity')}
            aria-valuetext={intensity + '%'} onChange={e => editor.setSurface(mode, area, { ...value, intensity: e.target.valueAsNumber })} />
          <span>{intensity}%</span>
        </div>}
      </div>
    })}
  </div>
}

export function DesignControls({ draft, editor, busy }: { draft: ProjectAppearance, editor: ProjectEditor, busy: boolean }) {
  const { t } = useLocale()
  return <fieldset className="flint-display" disabled={busy}>
    <legend>{t('Interface style')}</legend>
    <div className="flint-style-presets">
      {presets.map(({ name, settings }) => <button key={name} type="button" className="flint-button flint-button-secondary"
        onClick={() => editor.set({ light: {}, dark: {}, fill: 'palette', start: '', end: '', ...settings })}>{t(name)}</button>)}
    </div>
    <div className="flint-display-options">
      {(Object.keys(designChoices) as (keyof typeof designChoices)[]).map(k =>
        <label className="flint-field" key={k}>{t(designLabels[k])}
          <select value={draft.design?.[k] ?? ''} onChange={e =>
            editor.set({ design: { ...draft.design, [k]: e.target.value || undefined } })}>
            <option value="">{t('Default')}</option>
            {Object.entries(designChoices[k]).map(([key, name]) => <option key={key} value={key}>{t(name)}</option>)}
          </select>
        </label>)}
    </div>
  </fieldset>
}
