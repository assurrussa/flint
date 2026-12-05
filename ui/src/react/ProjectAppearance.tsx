import { useEffect, useId, useState, useSyncExternalStore } from 'react'

import {
  appearanceErrorTarget, appearanceStyle, fills, invalidColorMessage, modes, palettes, selectBackground, selectFill, validHexColor,
  type Fill, type Palette, type PreviewMode, type ProjectAppearance as Project, type ProjectEditor,
} from '../shared/appearance.ts'
import { localizedError } from '../shared/locale.ts'
import { reloadSettingsDraft } from '../shared/settingsDraft.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

const previewModes = ['light', 'dark'] as const
const primaryStops = {
  start: { label: 'Start color', picker: 'Pick start color' },
  end: { label: 'End color', picker: 'Pick end color' },
} as const
const backgroundStops = {
  start: { label: 'Background start color', picker: 'Pick background start color' },
  end: { label: 'Background end color', picker: 'Pick background end color' },
} as const

export function AppearancePreview({ project }: { project: Project }) {
  const { t } = useLocale()
  const heading = useId()
  const [mode, setMode] = useState<PreviewMode>('light')
  const style = appearanceStyle(project)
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
                   data-theme-mode={key} style={style} aria-label={t(modes[key])}>
            <h4>{t(modes[key])}</h4>
            <div className="flint-preview-window">
              <aside className="flint-preview-menu" aria-hidden="true">
                <span className="flint-preview-brand"><span>F</span>Flint</span>
                <span><Icon name="home" />{t('Home')}</span>
                <span className="flint-preview-active"><Icon name="grid" />{t('Categories')}</span>
                <span><Icon name="settings" />{t('Settings')}</span>
              </aside>
              <div className="flint-preview-shell">
                <div className="flint-preview-topbar" aria-hidden="true">
                  <Icon name="sidebar" />
                  <span><Icon name="search" /><span className="flint-preview-avatar">D</span></span>
                </div>
                <div className="flint-preview-content">
                  <div className="flint-preview-breadcrumb" aria-hidden="true">{t('Home')}<Icon name="chevron" />{t('Categories')}</div>
                  <div className="flint-preview-toolbar">
                    <strong>{t('Categories')}</strong>
                    <span className="flint-button">{t('Create')}</span>
                  </div>
                  <div className="flint-preview-filter" role="group" aria-label={t('Preview category filters')}>
                    <span className="flint-preview-input"><Icon name="search" />{t('Search by name')}</span>
                    <span className="flint-preview-input">{t('Enabled')}<Icon name="down" /></span>
                    <span className="flint-preview-action-secondary">{t('Filter')}</span>
                  </div>
                  <div className="flint-panel flint-table-wrap">
                    <table className="flint-table">
                      <thead><tr><th scope="col">{t('Name')}</th><th scope="col">{t('Enabled')}</th></tr></thead>
                      <tbody>
                        <tr><td><span className="flint-preview-link">{t('Office supplies')}</span></td><td><span className="flint-preview-status">{t('Yes')}</span></td></tr>
                        <tr><td><span className="flint-preview-link">{t('Office')}</span></td><td><span className="flint-preview-status" data-inactive="">{t('No')}</span></td></tr>
                      </tbody>
                    </table>
                  </div>
                </div>
              </div>
            </div>
          </section>
        ))}
      </div>
    </section>
  )
}

function ColorField({ id, label, picker, value, disabled, error, reset, onChange }: {
  id: string
  label: string
  picker: string
  value: string
  disabled: boolean
  error: string
  reset?: boolean
  onChange: (value: string) => void
}) {
  const { t } = useLocale()
  const swatch = validHexColor(value) ? value : undefined
  return (
    <div className="flint-field">
      <label htmlFor={id}>{t(label)}</label>
      <div className="flint-color-inputs">
        <span className="flint-color-picker" data-custom-color={swatch ? '' : undefined} style={{ backgroundColor: swatch }}>
          <input type="color" aria-label={t(picker)} value={swatch ?? '#000000'} disabled={disabled}
                 onChange={event => onChange(event.target.value.toUpperCase())} />
        </span>
        <input id={id} value={value} placeholder={reset ? t('From palette') : '#123456'} disabled={disabled}
               aria-invalid={!!error} aria-describedby={error ? id + '-error' : undefined}
               spellCheck={false} autoComplete="off" onChange={event => onChange(event.target.value)} />
        {reset && <button className="flint-color-reset" type="button" disabled={disabled || !value} onClick={() => onChange('')}>
          {t('Use palette color')}
        </button>}
      </div>
      {error && <p id={id + '-error'} className="flint-field-error">{error}</p>}
    </div>
  )
}

function FillField({ id, label, value, disabled, error, change }: {
  id: string
  label: string
  value: Fill
  disabled: boolean
  error: string
  change: (fill: Fill) => void
}) {
  const { t } = useLocale()
  return (
    <div className="flint-field">
      <label htmlFor={id}>{t(label)}</label>
      <div className="flint-theme-select">
        <select id={id} value={value} disabled={disabled}
                aria-invalid={!!error} aria-describedby={error ? id + '-error' : undefined}
                onChange={event => change(event.target.value as Fill)}>
          {Object.entries(fills).map(([key, name]) => <option key={key} value={key}>{t(name)}</option>)}
        </select>
        <Icon name="down" />
      </div>
      {error && <p id={id + '-error'} className="flint-field-error">{error}</p>}
    </div>
  )
}

export function ProjectAppearance({ editor }: { editor: ProjectEditor }) {
  const { t, language } = useLocale()
  const id = useId()
  const [mode, setMode] = useState<PreviewMode>('light')
  const { draft, dirty, invalidColors, conflict, busy: saving, unconfirmed, errors, errorCodes, errorParams, message, code, error } =
    useSyncExternalStore(editor.subscribe, editor.getState)
  const busy = saving || Boolean(unconfirmed)
  const invalid = Object.values(invalidColors).some(Boolean)
  const otherModeWithError = previewModes.find(key => key !== mode &&
    (Object.entries(invalidColors).some(([field, active]) => active && field.startsWith(key + '.')) ||
     Object.entries(errors).some(([field, message]) => !!message && field.startsWith(key + '.'))))
  const modeOptions = draft[mode]
  const background = modeOptions?.background
  const paletteErrorID = id + '-palette-error'

  useEffect(() => {
    const target = appearanceErrorTarget(errors, id)
    if (!target) return
    if (target.mode) setMode(target.mode)
    const frame = requestAnimationFrame(() => document.getElementById(target.id)?.focus())
    return () => cancelAnimationFrame(frame)
  }, [errors, id])

  function fieldError(key: keyof typeof errors) {
    return localizedError(language, errors[key], errorCodes[key], errorParams[key])
  }

  function colorError(key: keyof typeof invalidColors) {
    return invalidColors[key] ? t(invalidColorMessage) : fieldError(key)
  }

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
                <input id={key === draft.palette ? id + '-palette' : undefined}
                       className="flint-palette-radio" type="radio" name={id + '-palette'}
                       aria-invalid={!!errors.palette} aria-describedby={errors.palette ? paletteErrorID : undefined}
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
          {errors.palette && <p id={paletteErrorID} className="flint-field-error">{fieldError('palette')}</p>}
        </fieldset>

        <FillField id={id + '-fill'} label="Primary button fill" value={draft.fill} disabled={busy}
                   error={fieldError('fill')} change={fill => editor.set(selectFill(draft, fill))} />
        {draft.fill !== 'palette' && (
          <div className="flint-color-stops">
            {(draft.fill === 'gradient' ? ['start', 'end'] as const : ['start'] as const).map(key => (
              <ColorField key={key} id={id + '-' + key} {...primaryStops[key]} value={draft[key]} disabled={busy}
                          error={colorError(key)} onChange={value => editor.set({ [key]: value })} />
            ))}
          </div>
        )}

        <fieldset className="flint-mode-colors" disabled={busy}>
          <legend>{t('Mode colors')}</legend>
          <p className="flint-field-hint">{t('Links use the first button color or the theme accent unless you select a link color. Flint adjusts the tone for contrast.')}</p>
          <div className="flint-mode-options" role="group" aria-label={t('Colors for mode')}>
            {previewModes.map(key => (
              <button type="button" key={key} aria-pressed={mode === key} onClick={() => setMode(key)}>
                <Icon name={key === 'light' ? 'sun' : 'moon'} />{t(modes[key])}
              </button>
            ))}
          </div>
          {otherModeWithError && <p className="flint-field-error" role="status">
            {t('Check colors in {mode} mode.', { mode: t(modes[otherModeWithError]) })}
          </p>}
          <div className="flint-color-stops">
            <ColorField id={id + '-accent'} label="Accent color" picker="Pick accent color" value={modeOptions?.accent ?? ''}
                        disabled={busy} error={colorError(`${mode}.accent`)} reset onChange={value => editor.setMode(mode, { accent: value })} />
            <ColorField id={id + '-link'} label="Link color" picker="Pick link color" value={modeOptions?.link ?? ''}
                        disabled={busy} error={colorError(`${mode}.link`)} reset onChange={value => editor.setMode(mode, { link: value })} />
          </div>
          <FillField id={id + '-background-fill'} label="Page background" value={background?.fill ?? 'palette'} disabled={busy}
                     error={fieldError(`${mode}.background.fill`)} change={fill => editor.setMode(mode, { background: selectBackground(draft, mode, fill) })} />
          {background && background.fill !== 'palette' && (
            <div className="flint-color-stops">
              {(background.fill === 'gradient' ? ['start', 'end'] as const : ['start'] as const).map(key => (
                <ColorField key={key} id={id + '-background-' + key}
                            {...(background.fill === 'solid' ? { label: 'Background color', picker: 'Pick background color' } : backgroundStops[key])}
                            value={background[key]} disabled={busy} error={colorError(`${mode}.background.${key}`)}
                            onChange={value => editor.setMode(mode, { background: { ...background, [key]: value } })} />
              ))}
            </div>
          )}
          <button className="flint-color-reset flint-mode-reset" type="button"
                  disabled={busy || (!modeOptions?.accent && !modeOptions?.link && (!background || background.fill === 'palette'))}
                  onClick={() => void editor.reset(mode)}>
            {t('Reset colors for this mode')}
          </button>
        </fieldset>

        {invalid && <p className="flint-field-error" role="status">{t('Fix the highlighted colors before applying.')}</p>}
        {conflict ? (
          <section className="flint-conflict" role="alert">
            <h3>{t('Project appearance changed')}</h3>
            <p className="flint-conflict-summary">
              {t('The project appearance was updated. Your draft is still in the preview.')}
            </p>
            <div className="flint-actions">
              <button className="flint-button" type="button" disabled={busy || invalid} onClick={() => void editor.submit(true)}>
                {t('Apply draft to current revision')}
              </button>
              <button className="flint-button flint-button-secondary" type="button" disabled={busy} onClick={() => void editor.discardChanges()}>
                {t('Use current settings')}
              </button>
            </div>
          </section>
        ) : message && <p className={error ? 'flint-alert' : 'flint-status'} role="status">{localizedError(language, t(message), code)}</p>}
        <div className="flint-actions">
          <button className="flint-button" type="submit" disabled={busy || !!conflict || !dirty || invalid}>{t('Apply')}</button>
          <button className="flint-button flint-button-secondary" type="button" disabled={busy || (!dirty && !conflict)}
                  onClick={() => void editor.discardChanges()}>{t('Cancel')}</button>
          <button className="flint-color-reset flint-reset-appearance" type="button" disabled={busy}
                  onClick={() => void editor.reset()}>
            {t('Reset appearance')}
          </button>
          {unconfirmed && <button className="flint-button flint-button-secondary" type="button" onClick={() => void reloadSettingsDraft()}>
            {t('Reload current settings')}
          </button>}
        </div>
      </form>
      <AppearancePreview project={draft} />
    </div>
  )
}
