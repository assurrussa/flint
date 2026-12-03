import { useId, useState, useSyncExternalStore } from 'react'

import {
  describeProject, fills, invalidColorMessage, modes, palettes, primaryFillStyle, selectFill, validHexColor,
  type Fill, type Palette, type ProjectAppearance as Project, type ProjectEditor,
} from '../shared/appearance.ts'
import { localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'

const previewModes = ['light', 'dark'] as const

export function AppearancePreview({ project }: { project: Project }) {
  const { t } = useLocale()
  const heading = useId()
  const [mode, setMode] = useState<(typeof previewModes)[number]>('light')
  return (
    <section className="flint-previews" aria-labelledby={heading}>
      <div className="flint-previews-heading">
        <h3 id={heading}>{t('Preview')}</h3>
        <div className="flint-preview-modes" role="group" aria-label={t('Preview color mode')}>
          {previewModes.map(key => (
            <button type="button" key={key} aria-pressed={mode === key} onClick={() => setMode(key)}>{t(modes[key])}</button>
          ))}
        </div>
      </div>
      <div className="flint-preview-pair" data-preview-mode={mode}>
        {previewModes.map(key => (
          <section className="flint-preview" key={key} data-flint-preview="" data-palette={project.palette}
                   data-theme-mode={key} style={primaryFillStyle(project)} aria-label={t(modes[key])}>
            <h4>{t(modes[key])}</h4>
            <div className="flint-preview-window">
              <div className="flint-preview-menu" aria-hidden="true">
                <span>Flint</span>
                <span className="flint-preview-active">{t('Categories')}</span>
              </div>
              <div className="flint-preview-content">
                <div className="flint-preview-toolbar">
                  <strong>{t('Categories')}</strong>
                  <span className="flint-button">{t('Create')}</span>
                </div>
                <div className="flint-panel flint-table-wrap">
                  <table className="flint-table">
                    <thead><tr><th scope="col">{t('Name')}</th><th scope="col">{t('Enabled')}</th></tr></thead>
                    <tbody><tr><td><span className="flint-preview-link">{t('Office supplies')}</span></td><td>{t('Yes')}</td></tr></tbody>
                  </table>
                </div>
              </div>
            </div>
          </section>
        ))}
      </div>
    </section>
  )
}

export function ProjectAppearance({ editor }: { editor: ProjectEditor }) {
  const { t, language } = useLocale()
  const id = useId()
  const { draft, dirty, invalidColors, conflict, busy, errors, errorCodes, message, code, error } =
    useSyncExternalStore(editor.subscribe, editor.getState)
  const invalid = !!(invalidColors.start || invalidColors.end)
  const fillID = id + '-fill'
  const paletteErrorID = id + '-palette-error'
  return (
    <div className="flint-appearance-grid">
      <form className="flint-project-form" noValidate onSubmit={event => {
        event.preventDefault()
        void editor.submit()
      }}>
        <fieldset className="flint-palette-field" disabled={busy}
                  aria-describedby={errors.palette ? paletteErrorID : undefined}>
          <legend>{t('Project palette')}</legend>
          <div className="flint-palette-choices">
            {(Object.keys(palettes) as Palette[]).map(key => (
              <label className="flint-palette-choice" key={key}>
                <input className="flint-palette-radio" type="radio" name={id + '-palette'}
                       value={key} checked={draft.palette === key} onChange={() => editor.set({ palette: key })} />
                <span className="flint-palette-card">
                  <span className="flint-palette-swatch" data-palette={key} data-theme-mode="light" aria-hidden="true">
                    <span className="flint-palette-swatch-menu"><span /></span>
                    <span className="flint-palette-swatch-button" />
                  </span>
                  <span className="flint-palette-name">{palettes[key]}<span className="flint-palette-check" aria-hidden="true">✓</span></span>
                </span>
              </label>
            ))}
          </div>
          {errors.palette && <p id={paletteErrorID} className="flint-field-error">{localizedError(language, errors.palette, errorCodes.palette)}</p>}
        </fieldset>
        <div className="flint-field">
          <label htmlFor={fillID}>{t('Primary button fill')}</label>
          <select id={fillID} value={draft.fill} disabled={busy}
                  aria-invalid={!!errors.fill} aria-describedby={errors.fill ? fillID + '-error' : undefined}
                  onChange={event => editor.set(selectFill(draft, event.target.value as Fill))}>
            {Object.entries(fills).map(([key, name]) => <option key={key} value={key}>{t(name)}</option>)}
          </select>
          {errors.fill && <p id={fillID + '-error'} className="flint-field-error">{localizedError(language, errors.fill, errorCodes.fill)}</p>}
        </div>
        {draft.fill !== 'palette' && (
          <div className="flint-color-stops">
            {(draft.fill === 'gradient' ? ['start', 'end'] as const : ['start'] as const).map(key => {
              const colorID = id + '-' + key
              const colorError = invalidColors[key] ? t(invalidColorMessage) : localizedError(language, errors[key], errorCodes[key])
              return (
                <div className="flint-field" key={key}>
                  <label htmlFor={colorID}>{t(key === 'start' ? 'Start color' : 'End color')}</label>
                  <div className="flint-color-inputs">
                    <input type="color" aria-label={t(key === 'start' ? 'Pick start color' : 'Pick end color')}
                           value={validHexColor(draft[key]) ? draft[key] : '#000000'} disabled={busy}
                           onChange={event => editor.set({ [key]: event.target.value.toUpperCase() })} />
                    <input id={colorID} value={draft[key]} placeholder="#123456" disabled={busy}
                           aria-invalid={!!colorError} aria-describedby={colorError ? colorID + '-error' : undefined}
                           onChange={event => editor.set({ [key]: event.target.value })} />
                  </div>
                  {colorError && <p id={colorID + '-error'} className="flint-field-error">{colorError}</p>}
                </div>
              )
            })}
          </div>
        )}
        {conflict ? (
          <section className="flint-conflict" role="alert">
            <h3>{t('Project appearance changed')}</h3>
            <p className="flint-conflict-summary">
              {t('The project now uses {appearance}. Your draft is still in the preview.', { appearance: describeProject(conflict, language) })}
            </p>
            <div className="flint-actions">
              <button className="flint-button" type="button" disabled={busy || invalid} onClick={() => void editor.submit(true)}>
                {t('Apply draft to current revision')}
              </button>
              <button className="flint-button flint-button-secondary" type="button" disabled={busy} onClick={editor.discard}>
                {t('Use current settings')}
              </button>
            </div>
          </section>
        ) : message && <p className={error ? 'flint-alert' : 'flint-status'} role="status">{localizedError(language, t(message), code)}</p>}
        <div className="flint-actions">
          <button className="flint-button" type="submit" disabled={busy || !!conflict || !dirty || invalid}>{t('Apply')}</button>
          <button className="flint-button flint-button-secondary" type="button" disabled={busy || (!dirty && !conflict)}
                  onClick={editor.discard}>{t('Cancel')}</button>
        </div>
      </form>
      <AppearancePreview project={draft} />
    </div>
  )
}
