import { useLayoutEffect, useState, useSyncExternalStore } from 'react'

import {
  appearanceURL, createProjectEditor, currentAppearance, describeProject, fills, palettes,
  primaryFillStyle, selectFill, type Fill, type Mode, type Palette, type ProjectAppearance,
} from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { ModeSelect } from './ModeSelect.tsx'
import { Shell } from './Shell.tsx'

function Preview({ project, mode }: { project: ProjectAppearance, mode: Mode }) {
  return (
    <section className="flint-preview" data-flint-preview="" data-palette={project.palette}
             data-theme-mode={mode} style={primaryFillStyle(project)} aria-labelledby="flint-preview-heading">
      <h3 id="flint-preview-heading">Preview</h3>
      <div className="flint-field">
        <label htmlFor="preview-name">Name</label>
        <input id="preview-name" value="Office supplies" readOnly tabIndex={-1} />
      </div>
      <div className="flint-panel flint-table-wrap">
        <table className="flint-table">
          <thead><tr><th scope="col">Name</th><th scope="col">Enabled</th></tr></thead>
          <tbody><tr><td>Office</td><td>Yes</td></tr></tbody>
        </table>
      </div>
      <div className="flint-actions">
        <button className="flint-button" type="button" tabIndex={-1}>Save</button>
        <a href="#flint-preview-heading" tabIndex={-1}>Example link</a>
      </div>
    </section>
  )
}

function ProjectSettings({ initial, mode }: { initial: ProjectAppearance, mode: Mode }) {
  const [editor] = useState(() => createProjectEditor(initial))
  const { draft, conflict, busy, errors, message, error } = useSyncExternalStore(editor.subscribe, editor.getState)
  return (
    <div className="flint-appearance-grid">
      <form className="flint-project-form" noValidate onSubmit={event => {
        event.preventDefault()
        void editor.submit()
      }}>
        <div className="flint-field">
          <label htmlFor="flint-project-palette">Project palette</label>
          <select id="flint-project-palette" value={draft.palette} disabled={busy}
                  aria-invalid={!!errors.palette} aria-describedby={errors.palette ? 'project-palette-error' : undefined}
                  onChange={event => editor.set({ palette: event.target.value as Palette })}>
            {Object.entries(palettes).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
          </select>
          {errors.palette && <p id="project-palette-error" className="flint-field-error">{errors.palette}</p>}
        </div>
        <div className="flint-field">
          <label htmlFor="flint-project-fill">Primary button fill</label>
          <select id="flint-project-fill" value={draft.fill} disabled={busy}
                  aria-invalid={!!errors.fill} aria-describedby={errors.fill ? 'project-fill-error' : undefined}
                  onChange={event => editor.set(selectFill(draft, event.target.value as Fill))}>
            {Object.entries(fills).map(([key, name]) => <option key={key} value={key}>{name}</option>)}
          </select>
          {errors.fill && <p id="project-fill-error" className="flint-field-error">{errors.fill}</p>}
        </div>
        {draft.fill !== 'palette' && (
          <div className="flint-color-stops">
            {(draft.fill === 'gradient' ? ['start', 'end'] as const : ['start'] as const).map(key => (
              <div className="flint-field" key={key}>
                <label htmlFor={`project-${key}`}>{key === 'start' ? 'Start color' : 'End color'}</label>
                <input id={`project-${key}`} value={draft[key]} placeholder="#123456" disabled={busy}
                       aria-invalid={!!errors[key]} aria-describedby={errors[key] ? `project-${key}-error` : undefined}
                       onChange={event => editor.set({ [key]: event.target.value })} />
                {errors[key] && <p id={`project-${key}-error`} className="flint-field-error">{errors[key]}</p>}
              </div>
            ))}
          </div>
        )}
        {conflict ? (
          <section className="flint-conflict" role="alert">
            <h3>Project appearance changed</h3>
            <p className="flint-conflict-summary">
              The project now uses {describeProject(conflict)}. Your draft is still in the preview.
            </p>
            <div className="flint-actions">
              <button className="flint-button" type="button" disabled={busy} onClick={() => void editor.submit(true)}>
                Apply draft to current revision
              </button>
              <button className="flint-button flint-button-secondary" type="button" disabled={busy} onClick={editor.discard}>
                Use current settings
              </button>
            </div>
          </section>
        ) : message && <p className={error ? 'flint-alert' : 'flint-status'} role="status">{message}</p>}
        <div className="flint-actions">
          <button className="flint-button" type="submit" disabled={busy || !!conflict}>Apply</button>
          {draft.fill !== 'palette' && (
            <button className="flint-button flint-button-secondary" type="button" disabled={busy}
                    onClick={() => editor.set(selectFill(draft, 'palette'))}>Use palette fill</button>
          )}
        </div>
      </form>
      <Preview project={draft} mode={mode} />
    </div>
  )
}

export function AppearancePage(props: ShellProps) {
  const live = useSyncExternalStore(currentAppearance.subscribe, currentAppearance.getState)
  useLayoutEffect(() => currentAppearance.receive(props.appearance), [props.appearance])
  return (
    <Shell {...props} title="Appearance" active={appearanceURL}>
      <header className="flint-heading"><h1>Appearance</h1></header>
      <div className="flint-appearance">
        <section className="flint-panel flint-section" aria-labelledby="personal-settings">
          <h2 id="personal-settings">Personal settings</h2>
          <ModeSelect label="Personal color mode" />
        </section>
        <section className="flint-panel flint-section" aria-labelledby="project-settings">
          <h2 id="project-settings">Project appearance</h2>
          {live.canEditProject ? <ProjectSettings initial={live.project} mode={live.mode} /> : (
            <div className="flint-appearance-grid">
              <p>Current palette is {palettes[live.project.palette]}.</p>
              <Preview project={live.project} mode={live.mode} />
            </div>
          )}
        </section>
      </div>
    </Shell>
  )
}
