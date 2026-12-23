import { useId, useLayoutEffect, useRef } from 'react'

import type { EditorValue } from '../shared/contracts.ts'
import { focusInvalidEditorField } from '../shared/editor.ts'
import { openActionDialog } from '../shared/presentation.ts'
import { actionFields, actionSummary, type ActionDraft } from '../shared/recordActions.ts'
import { EditorField } from './EditorField.tsx'
import { useLocale } from './locale.ts'

export function ActionDialog({ draft, busy, cancel, change, submit, focusFallback }: {
  draft: ActionDraft
  busy: boolean
  cancel: () => void
  change: (key: string, value: EditorValue) => void
  submit: () => void
  focusFallback?: () => HTMLElement | null
}) {
  const { language, t } = useLocale()
  const dialog = useRef<HTMLDialogElement>(null)
  const form = useRef<HTMLFormElement>(null)
  const { control } = draft
  const summary = actionSummary(draft)
  const id = useId()
  useLayoutEffect(() => openActionDialog(dialog.current!, cancel, draft.trigger, focusFallback), [])
  useLayoutEffect(() => {
    if (draft.validation && !busy && form.current) focusInvalidEditorField(form.current)
  }, [draft.validation, busy])

  return <dialog ref={dialog} className="flint-editor-dialog flint-action-dialog" data-surface="modal" data-size="sm"
    aria-labelledby={id}>
    <div className="flint-edit">
      <header className="flint-heading"><h1 id={id}>{control.title}</h1></header>
      <form className="flint-panel flint-form" ref={form} onSubmit={event => { event.preventDefault(); submit() }}>
        {draft.previousCount !== undefined && <div className="flint-conflict" role="alert" tabIndex={-1} data-validation-summary={draft.message ? undefined : ''}>
          <h2>{t('The selection changed.')}</h2>
          <p>{t('No changes were made. Review the updated selection before confirming.')}</p>
          <div>{t('Previously selected: {count}', { count: draft.previousCount })}</div>
          <strong>{t('Available now: {count}', { count: control.records.length })}</strong>
        </div>}
        <div className="flint-action-selection">
          {!control.row && draft.previousCount === undefined && <strong>{t('Records to update: {count} of {total}', { count: control.records.length, total: summary.total })}</strong>}
          {!!summary.visible.length && <div className="flint-action-ids">
            {summary.visible.map(row => <span key={row.id}>#{row.id}</span>)}
          </div>}
          {!!summary.remaining.length && <details>
            <summary>{t('Show {count} more', { count: summary.remaining.length })}</summary>
            <div className="flint-action-ids">{summary.remaining.map(row => <span key={row.id}>#{row.id}</span>)}</div>
          </details>}
          {!!control.skipped.length && <details>
            <summary>{t('Skipped {count}', { count: control.skipped.length })}</summary>
            {summary.excluded.map(item => <div key={item.id}>#{item.id} · {item.reason}</div>)}
            {!!summary.hidden && <div>{t('Unavailable: {count}', { count: summary.hidden })}</div>}
          </details>}
        </div>
        {draft.message && <p role="alert" data-validation-summary="" tabIndex={-1} className="flint-field-error">{t(draft.message)}</p>}
        {actionFields(draft, language).map(({ field, value, error, choices, searchUrl }) =>
          <EditorField key={field.key} prefix={id + '-'} field={field} choices={choices} searchUrl={searchUrl} allowEmptySelection value={value}
            previewAside={false} disabled={busy || !!field.inactive} error={error} readOnlyFile={false}
            onChange={value => change(field.key, value)} onFile={() => {}} onAdopt={() => {}} onRetry={() => {}} toggleRemoval={() => {}} />
        )}
        <footer className="flint-actions flint-editor-actions">
          <button className="flint-button flint-button-secondary" type="button" disabled={busy} onClick={cancel}>{t('Close')}</button>
          <button className={'flint-button' + (control.action.danger ? ' flint-confirm-danger' : '')}
            type="submit" disabled={busy || !!control.disabled}>{control.label}</button>
        </footer>
      </form>
    </div>
  </dialog>
}
