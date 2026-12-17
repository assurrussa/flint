import { useLayoutEffect, useRef, useState, useSyncExternalStore } from 'react'

import { createImportPreview, importView, type ImportOptions } from '../shared/importPreview.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { useLocale } from './locale.ts'
import '../shared/importPreview.css'

export function ImportDialog(props: ImportOptions & { trigger: HTMLButtonElement, close: (refresh: boolean) => void }) {
  const { language, t } = useLocale()
  const dialog = useRef<HTMLDialogElement>(null)
  const errors = useRef<HTMLDivElement>(null)
  const [background, setBackground] = useState(false)
  const [controller] = useState(() => createImportPreview({ ...props, queued: () => props.close(false) }))
  const state = useSyncExternalStore(controller.subscribe, controller.getState)
  const { columns, preview, report } = state
  const view = importView(state, props, language)
  const dismiss = () => controller.close(props.close)
  useLayoutEffect(() => {
    const close = openFormDialog(dialog.current!, dismiss, props.trigger)
    void controller.open()
    return () => { controller.dispose(); close() }
  }, [])

  return <dialog ref={dialog} className="flint-editor-dialog flint-import" data-surface="modal" data-size="lg"
    aria-labelledby="flint-import-title">
    <div className="flint-edit">
      <header className="flint-heading"><h1 id="flint-import-title">{t(report || props.operation?.reportUrl ? 'Import report' : 'Import preview')}</h1></header>
      <form className="flint-form" onSubmit={event => { event.preventDefault(); void controller.preview() }}>
        <ol className="flint-import-steps" aria-label={t('Import steps')}>
          {view.stages.map(stage => <li key={stage.label} aria-current={stage.current ? 'step' : undefined}>{t(stage.label)}</li>)}
        </ol>
        {props.queueUrl && <label className="flint-filter-toggle">
          <input type="checkbox" checked={background} disabled={view.locked || state.hasFile}
            onChange={event => setBackground(event.currentTarget.checked)} />{t('Preview in background')}
        </label>}
        {!props.operation && !view.committed && <div className="flint-field">
          <label htmlFor="flint-import-file">{t('Choose a file')}</label>
          <input id="flint-import-file" type="file" accept={view.accept} aria-describedby="flint-import-hint" disabled={view.locked}
            onChange={event => void controller.select(event.currentTarget.files?.[0], background)} />
          <small id="flint-import-hint">{view.formats}{view.limit && ' · ' + view.limit} · {t(props.applyUrl
            ? 'Review the file before applying changes.' : 'Preview only. No records will change.')}</small>
        </div>}
        {columns && <section className="flint-import-mapping">
          <h2>{t('Match columns')}</h2>
          {view.columnError ? <p role="alert" className="flint-field-error">{view.columnError}</p>
            : !view.complete && <p>{t('Choose a different column for each field.')}</p>}
          <div className="flint-import-fields">
            {view.fields.map(field => <div className="flint-field" key={field.key}>
              <label htmlFor={'flint-import-column-' + field.key}>{field.label}</label>
              <select id={'flint-import-column-' + field.key} value={field.column} disabled={view.locked || !!view.columnError}
                aria-invalid={!field.column && !view.columnError || undefined}
                onChange={event => controller.assign(field.key, Number(event.currentTarget.value))}>
                <option value="0">{t('Choose column')}</option>
                {columns.headers.map((header, i) => <option key={i} value={i + 1}>{header}</option>)}
              </select>
              {!!field.column && <small>{t('Example: {value}', { value: field.sample || '—' })}</small>}
            </div>)}
          </div>
        </section>}
        {view.confirmBefore && <p>{view.confirmBefore}</p>}
        {state.error && <p role="alert" className="flint-field-error">{t(state.error)}</p>}
        {state.busy && <p role="status">{t(state.queuing ? 'Queuing…' : state.applying ? 'Applying import…' : 'Checking file…')}</p>}
        {(preview || report) && <>
          <dl className="flint-import-summary" aria-live="polite">
            {view.summary?.map(([label, count]) => <div key={label}><dt>{t(label)}</dt><dd>{count}</dd></div>)}
          </dl>
          {(view.needsCorrection || view.errorCount > 0) && <div className="flint-import-issues">
            {view.needsCorrection && <p>{t('Correct the file or column mapping and preview it again.')}</p>}
            {view.errorCount > 0 && <button type="button" className="flint-button flint-button-secondary"
              onClick={() => errors.current?.focus()}>{t('View errors ({count})', { count: view.errorCount })}</button>}
          </div>}
          <section className="flint-import-rows">
            <div className="flint-import-header">
              <h2>{t(view.rowTitle)}</h2>
              {preview && <label className="flint-filter-toggle">
                <input type="checkbox" checked={state.issuesOnly} onChange={event => controller.filter(event.currentTarget.checked)} />
                {t('Only rows with issues')}
              </label>}
            </div>
            {preview && preview.total > preview.rows.length && <small>{t('Showing the first {count} of {total} rows.', {
              count: preview.rows.length, total: preview.total,
            })}</small>}
            <div key={state.page} className="flint-import-scroll" tabIndex={0}>
              <table aria-label={t(view.rowTitle)}>
                <thead><tr><th>{t('Row')}</th><th>{t('Status')}</th>
                  {preview && view.fields.map(field => <th key={field.key}>{field.label}</th>)}
                </tr></thead>
                <tbody>
                  {view.rows?.map(row => <tr key={row.number}>
                    <th scope="row">{row.number}</th>
                    <td><span className="flint-record-badge" data-tone={row.tone}>{row.label}</span></td>
                    {preview && view.fields.map(field => <td key={field.key}>{row.values?.[field.key]}</td>)}
                  </tr>)}
                  {!view.rows?.length && <tr><td colSpan={view.fields.length + 2}>{t('No issues in these preview rows.')}</td></tr>}
                </tbody>
              </table>
            </div>
            {view.pageCount > 1 && <div className="flint-import-header">
              <button type="button" className="flint-button flint-button-secondary" disabled={state.page === 1}
                onClick={() => controller.page(state.page - 1)}>{t('Previous')}</button>
              <span aria-live="polite">{t('Page {page} of {pages}', { page: state.page, pages: view.pageCount })}</span>
              <button type="button" className="flint-button flint-button-secondary" disabled={state.page === view.pageCount}
                onClick={() => controller.page(state.page + 1)}>{t('Next')}</button>
            </div>}
          </section>
          {view.errorCount > 0 && <section className="flint-import-rows">
            <h2>{t('Row errors')} ({view.errorCount})</h2>
            {view.errors && view.errorCount > view.errors.length &&
              <small>{t('Showing the first {count} errors.', { count: view.errors.length })}</small>}
            <div ref={errors} className="flint-import-scroll" tabIndex={0} role="region" aria-label={t('Row errors')}>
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
          <button type="button" className="flint-button flint-button-secondary" disabled={state.applying} onClick={dismiss}>{t('Close')}</button>
          {view.showPreview && !state.retry && <button type="submit" className={view.canApply ? 'flint-button flint-button-secondary' : 'flint-button'}
            disabled={!view.canPreview || state.busy || !view.complete}>{t('Preview')}</button>}
          {view.canApply && <button type="button" className="flint-button" disabled={state.busy}
            onClick={event => void controller.apply(event.currentTarget)}>{t(state.retry ? 'Retry' : 'Apply import')}</button>}
        </footer>
      </form>
    </div>
  </dialog>
}
