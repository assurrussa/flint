import { useEffect, useReducer, useState } from 'react'
import { translationEditor, type TranslationTarget } from '../shared/assistant.ts'
import { textLimit } from '../form/length.ts'
import { useLocale } from './locale.ts'

export default function TranslationDraft({ target, maxLength, accept }: {
  target: TranslationTarget, maxLength?: number, accept: (value: string) => void,
}) {
  const { t } = useLocale()
  const [, refresh] = useReducer(n => n + 1, 0)
  const [editor] = useState(() => translationEditor(target, refresh))
  useEffect(() => editor.dispose, [editor])
  const { busy, draft, message } = editor.get()
  const limit = textLimit({ maxLength }, draft, false, t)
  const invalid = draft && target.validTags && !target.validTags(draft)
  return <div className="flint-translation">
    {draft === undefined && !busy && <button type="button" className="flint-button flint-button-secondary"
      onClick={() => void editor.generate()}>{target.action ? t(target.action) :
        <>{t('Translate saved text')} · {target.sourceLocale} → {target.locale}</>}</button>}
    {draft !== undefined && <>
      <label>{t(target.draftLabel ?? 'Translation draft')}<textarea rows={3} value={draft} onChange={e => editor.change(e.currentTarget.value)} /></label>
      {limit?.over && <small role="alert">{limit.label}</small>}
      {invalid && <small role="alert">{t('Check the suggested tags.')}</small>}
      <button type="button" className="flint-button" disabled={!draft.trim() || limit?.over || !!invalid}
        onClick={() => { accept(draft); editor.cancel() }}>{t('Use draft')}</button>
    </>}
    {(busy || draft !== undefined) && <button type="button" className="flint-button flint-button-secondary" onClick={editor.cancel}>{t('Cancel')}</button>}
    <span role="status">{busy ? t('Loading…') : message && t(message)}</span>
  </div>
}
