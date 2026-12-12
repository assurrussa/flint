import { useLayoutEffect, useRef } from 'react'

import type { EditorValue } from '../shared/contracts.ts'
import { focusInvalidEditorField } from '../shared/editor.ts'
import { openFormDialog } from '../shared/presentation.ts'
import { actionFields, type ActionDraft } from '../shared/recordActions.ts'
import { EditorField } from './EditorField.tsx'
import { useLocale } from './locale.ts'

export function ActionDialog({ draft, busy, cancel, change, submit }: {
  draft: ActionDraft
  busy: boolean
  cancel: () => void
  change: (key: string, value: EditorValue) => void
  submit: () => void
}) {
  const { language, t } = useLocale()
  const dialog = useRef<HTMLDialogElement>(null)
  const form = useRef<HTMLFormElement>(null)
  const { control } = draft
  useLayoutEffect(() => openFormDialog(dialog.current!, cancel, draft.trigger), [])
  useLayoutEffect(() => {
    if (draft.validation && !busy && form.current) focusInvalidEditorField(form.current)
  }, [draft.validation, busy])

  return <dialog ref={dialog} className="flint-editor-dialog flint-action-dialog" data-surface="modal" data-size="sm"
    aria-labelledby="flint-action-title">
    <div className="flint-edit">
      <header className="flint-heading"><h1 id="flint-action-title">{control.title}</h1></header>
      <form className="flint-panel flint-form" ref={form} onSubmit={event => { event.preventDefault(); submit() }}>
        {draft.message && <p role="alert" data-validation-summary="" tabIndex={-1} className="flint-field-error">{t(draft.message)}</p>}
        {actionFields(draft, language).map(({ field, value, error, choices }) =>
          <EditorField key={field.key} prefix="action-" field={field} choices={choices} allowEmptySelection value={value}
            previewAside={false} disabled={busy || !!field.inactive} error={error} readOnlyFile={false}
            onChange={value => change(field.key, value)} onFile={() => {}} onAdopt={() => {}} onRetry={() => {}} toggleRemoval={() => {}} />
        )}
        <footer className="flint-actions flint-editor-actions">
          <button className="flint-button flint-button-secondary" type="button" disabled={busy} onClick={cancel}>{t('Close')}</button>
          <button className={'flint-button' + (control.action.danger ? ' flint-confirm-danger' : '')}
            type="submit" disabled={busy}>{control.label}</button>
        </footer>
      </form>
    </div>
  </dialog>
}
