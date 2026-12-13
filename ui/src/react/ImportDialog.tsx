import { useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'

import { createImportPreview, importView, type ImportOptions } from '../shared/importPreview.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { useLocale } from './locale.ts'
import '../shared/importPreview.css'

export function ImportDialog(props: ImportOptions & { trigger: HTMLButtonElement, close: () => void }) {
  const { language, t } = useLocale()
  const dialog = useRef<HTMLDialogElement>(null)
  const [controller] = useState(() => createImportPreview(props))
  const state = useSyncExternalStore(controller.subscribe, controller.getState)
  const { columns, preview } = state
  const view = importView(state, props, language)
  useLayoutEffect(() => {
    const close = openFormDialog(dialog.current!, props.close, props.trigger)
    return () => { controller.dispose(); close() }
  }, [])

  return <dialog ref={dialog} className="flint-editor-dialog flint-import" data-surface="modal" data-size="lg"
    aria-labelledby="flint-import-title">
    <div className="flint-edit">
      <header className="flint-heading"><h1 id="flint-import-title">{t('Import preview')}</h1></header>
      <form className="flint-form" onSubmit={event => { event.preventDefault(); void controller.preview() }}>
        <div className="flint-field">
          <label htmlFor="flint-import-file">{t('Choose a file')}</label>
          <input id="flint-import-file" type="file" accept={view.accept} aria-describedby="flint-import-hint"
            onChange={event => void controller.select(event.currentTarget.files?.[0])} />
          <small id="flint-import-hint">{view.formats}{view.limit && ' · ' + view.limit} · {t('Preview only. No records will change.')}</small>
        </div>
        {columns && <section className="flint-import-mapping">
          <h2>{t('Match columns')}</h2>
          {view.columnError ? <p role="alert" className="flint-field-error">{view.columnError}</p>
            : !view.complete && <p>{t('Choose a different column for each field.')}</p>}
          <div className="flint-import-fields">
            {view.fields.map(field => <div className="flint-field" key={field.key}>
              <label htmlFor={'flint-import-column-' + field.key}>{field.label}</label>
              <select id={'flint-import-column-' + field.key} value={field.column} disabled={!!view.columnError}
                onChange={event => controller.assign(field.key, Number(event.currentTarget.value))}>
                <option value="0">{t('Choose column')}</option>
                {columns.headers.map((header, i) => <option key={i} value={i + 1}>{header}</option>)}
              </select>
              {!!field.column && <small>{t('Example: {value}', { value: field.sample || '—' })}</small>}
            </div>)}
          </div>
        </section>}
        {state.error && <p role="alert" className="flint-field-error">{t(state.error)}</p>}
        {state.busy && <p role="status">{t('Checking file…')}</p>}
        {preview && <>
          <dl className="flint-import-summary" aria-live="polite">
            {view.summary?.map(([label, count]) => <div key={label}><dt>{t(label)}</dt><dd>{count}</dd></div>)}
          </dl>
          <section className="flint-import-rows">
            <div className="flint-import-header">
              <h2>{t('Preview rows')}</h2>
              <label className="flint-filter-toggle">
                <input type="checkbox" checked={state.issuesOnly} onChange={event => controller.filter(event.currentTarget.checked)} />
                {t('Only rows with issues')}
              </label>
            </div>
            {preview.total > preview.rows.length && <small>{t('Showing the first {count} of {total} rows.', {
              count: preview.rows.length, total: preview.total,
            })}</small>}
            <div className="flint-import-scroll" tabIndex={0}>
              <table aria-label={t('Preview rows')}>
                <thead><tr><th>{t('Row')}</th><th>{t('Status')}</th>
                  {view.fields.map(field => <th key={field.key}>{field.label}</th>)}
                </tr></thead>
                <tbody>
                  {view.rows?.map(row => <tr key={row.number}>
                    <th scope="row">{row.number}</th>
                    <td><span className="flint-record-badge" data-tone={row.tone}>{row.label}</span></td>
                    {view.fields.map(field => <td key={field.key}>{row.values[field.key]}</td>)}
                  </tr>)}
                  {!view.rows?.length && <tr><td colSpan={view.fields.length + 2}>{t('No issues in these preview rows.')}</td></tr>}
                </tbody>
              </table>
            </div>
          </section>
          {preview.errorCount > 0 && <section className="flint-import-rows">
            <h2>{t('Row errors')} ({preview.errorCount})</h2>
            {preview.errorCount > preview.errors.length &&
              <small>{t('Showing the first {count} errors.', { count: preview.errors.length })}</small>}
            <div className="flint-import-scroll" tabIndex={0}>
              <table aria-label={t('Row errors')}>
                <thead><tr><th>{t('Row')}</th><th>{t('Field')}</th><th>{t('Error')}</th></tr></thead>
                <tbody>{view.errors?.map((error, i) => <tr key={i}>
                  <th scope="row">{error.number}</th><td>{error.field}</td><td>{error.message}</td>
                </tr>)}</tbody>
              </table>
            </div>
          </section>}
        </>}
        <footer className="flint-actions flint-editor-actions">
          <button type="button" className="flint-button flint-button-secondary" onClick={props.close}>{t('Close')}</button>
          <button type="submit" className="flint-button" disabled={!state.hasFile || state.busy || !view.complete}>{t('Preview')}</button>
        </footer>
      </form>
    </div>
  </dialog>
}
