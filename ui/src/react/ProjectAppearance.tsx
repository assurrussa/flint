import { useEffect, useId, useState, useSyncExternalStore } from 'react'

import {
  appearanceErrorTarget, appearanceStyle, backgroundIntensity, buttonFills, fills, fillSource, invalidColorMessage, modes, palettes, selectBackground, selectFill, validHexColor,
  type Fill, type Palette, type PreviewMode, type ProjectAppearance as Project, type ProjectEditor,
} from '../shared/appearance.ts'
import { localizedError } from '../shared/locale.ts'
import { reloadSettingsDraft } from '../shared/settingsDraft.ts'
import { DesignControls, SurfaceControls } from './DesignControls.tsx'
import { GradientControls } from './GradientControls.tsx'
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

export function AppearancePreview({ project, mode: editorMode, onModeChange }: {
  project: Project
  mode?: PreviewMode
  onModeChange?: (mode: PreviewMode) => void
}) {
  const { t } = useLocale()
  const heading = useId()
  const [localMode, setLocalMode] = useState<PreviewMode>('light')
  const [phone, setPhone] = useState(false)
  const mode = editorMode ?? localMode
  const setMode = onModeChange ?? setLocalMode
  const style = appearanceStyle(project)
  return (
    <section className="flint-previews" data-device={phone ? 'phone' : 'desktop'} aria-labelledby={heading}>
      <div className="flint-previews-heading">
        <div>
          <h3 id={heading}>{t('Preview')}</h3>
          <p className="flint-field-hint">{t('Compare the light and dark modes before applying changes.')}</p>
        </div>
        <div className="flint-preview-devices" role="group" aria-label={t('Preview device')}>
          <button type="button" aria-pressed={!phone} onClick={() => setPhone(false)}>{t('Desktop')}</button>
          <button type="button" aria-pressed={phone} onClick={() => setPhone(true)}>{t('Phone')}</button>
        </div>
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
            <h4>{t(modes[key])}<Icon name={key === 'light' ? 'sun' : 'moon'} /></h4>
            <div className="flint-preview-content"><div className="flint-preview-nav" aria-hidden="true"><i /><i /><i /></div>
              <div className="flint-preview-field">
                <strong>{t('Name')}</strong>
                <span className="flint-preview-input">Signal Lamp</span>
                <div className="flint-preview-actions">
                  <span className="flint-preview-link">{t('Sample link')}</span>
                  <span className="flint-button">{t('Sample button')}</span>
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
  const intensity = background && backgroundIntensity(background, mode)
  const intensityID = id + '-background-intensity'
  const intensityError = fieldError(`${mode}.background.intensity`)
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
          <legend>{t('Project palette')}<span aria-hidden="true">{palettes[draft.palette]}</span></legend>
          <p className="flint-field-hint">{t('Choose a palette for both light and dark modes.')}</p>
          <div className="flint-palette-choices">
            {(Object.keys(palettes) as Palette[]).map(key => (
              <label className="flint-palette-choice" key={key}>
                <input id={key === draft.palette ? id + '-palette' : undefined}
                       className="flint-palette-radio" type="radio" name={id + '-palette'}
                       aria-invalid={!!errors.palette} aria-describedby={errors.palette ? paletteErrorID : undefined}
                       value={key} checked={draft.palette === key} onChange={() => editor.set({ palette: key })} />
                <span className="flint-palette-card">
                  <span className="flint-palette-swatch" data-palette={key} aria-hidden="true">
                    {previewModes.map(mode => <span key={mode} data-theme-mode={mode} />)}
                  </span>
                  <span className="flint-palette-name">{palettes[key]}<span className="flint-palette-check" aria-hidden="true"><Icon name="check" /></span></span>
                </span>
              </label>
            ))}
          </div>
          {errors.palette && <p id={paletteErrorID} className="flint-field-error">{fieldError('palette')}</p>}
        </fieldset>

        <fieldset className="flint-primary-colors" disabled={busy}>
          <legend>{t('Primary button fill')}</legend>
          <div className="flint-fill-options">
            {(Object.keys(buttonFills) as Fill[]).map(fill => (
              <label key={fill}>
                <input type="radio" name={id + '-fill'} value={fill} checked={draft.fill === fill}
                       id={draft.fill === fill ? id + '-fill' : undefined}
                       aria-invalid={!!errors.fill} aria-describedby={errors.fill ? id + '-fill-error' : undefined}
                       onChange={() => editor.set(selectFill(draft, fill))} />
                <span>{t(buttonFills[fill])}</span>
              </label>
            ))}
          </div>
          {errors.fill && <p id={id + '-fill-error'} className="flint-field-error">{fieldError('fill')}</p>}
          <p className="flint-field-hint">{t(fillSource(draft, mode), { palette: palettes[draft.palette] })}</p>
          {draft.fill !== 'palette' && (
            <div className="flint-color-stops">
              {(draft.fill === 'gradient' ? ['start', 'end'] as const : ['start'] as const).map(key => (
                <ColorField key={key} id={id + '-' + key} {...primaryStops[key]} value={draft[key]} disabled={busy}
                            error={colorError(key)} onChange={value => editor.set({ [key]: value })} />
              ))}
            </div>
          )}
          <GradientControls editor={editor} draft={draft} mode={mode} />
        </fieldset>

        <AppearancePreview project={draft} mode={mode} onModeChange={setMode} />

        <div className="flint-project-fields">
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
            <button className="flint-color-reset flint-mode-reset" type="button"
                    disabled={busy || (!modeOptions?.accent && !modeOptions?.link)}
                    onClick={() => void editor.reset(mode)}>
              {t('Reset accent and link')}
            </button>
            <div className="flint-background-controls">
              <FillField id={id + '-background-fill'} label="Page background" value={background?.fill ?? 'palette'} disabled={busy}
                         error={fieldError(`${mode}.background.fill`)} change={fill => editor.setMode(mode, { background: selectBackground(draft, mode, fill) })} />
              {background && background.fill !== 'palette' && <>
                <div className="flint-color-stops">
                  {(background.fill === 'gradient' ? ['start', 'end'] as const : ['start'] as const).map(key => (
                    <ColorField key={key} id={id + '-background-' + key}
                                {...(background.fill === 'solid' ? { label: 'Background color', picker: 'Pick background color' } : backgroundStops[key])}
                                value={background[key]} disabled={busy} error={colorError(`${mode}.background.${key}`)}
                                onChange={value => editor.setMode(mode, { background: { ...background, [key]: value } })} />
                  ))}
                </div>
                <div className="flint-background-intensity">
                  <label htmlFor={intensityID}>{t('Background intensity')}</label>
                  <span aria-hidden="true">{intensity}%</span>
                  <input id={intensityID} type="range" min="0" max="100" step="1" value={intensity}
                         aria-valuetext={intensity + '%'} aria-invalid={!!intensityError}
                         aria-describedby={intensityID + (intensityError ? '-error' : '-hint')}
                         onChange={event => editor.setMode(mode, { background: { ...background, intensity: event.currentTarget.valueAsNumber } })} />
                  {intensityError && <p id={intensityID + '-error'} className="flint-field-error">{intensityError}</p>}
                  <p id={intensityID + '-hint'} className="flint-field-hint">
                    {t('Lower intensity softens the background without changing your chosen colors.')}
                  </p>
                </div>
              </>}
              <button className="flint-color-reset" type="button" disabled={busy || !background || background.fill === 'palette'}
                      onClick={() => void editor.resetBackground(mode)}>
                {t('Reset background')}
              </button>
            </div>
            <SurfaceControls editor={editor} mode={mode} draft={draft} />
          </fieldset>

          <DesignControls editor={editor} draft={draft} busy={busy} />
        </div>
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
    </div>
  )
}
