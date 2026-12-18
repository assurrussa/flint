import type { FieldGroup } from '../shared/presentation.ts'
import { panelURL } from '../shared/panelPath.ts'
import type { FormEditor } from '../shared/repeater.ts'
import { SectionConflict } from './SectionConflict.tsx'
import { useLocale } from './locale.ts'

export function SectionActions({ group, editor }: { group: FieldGroup, editor: FormEditor }) {
  const { t } = useLocale()
  const controls = group.controls
  if (!controls) return null
  const { key, conflict, busy, saving, dirty, message, error } = controls
  return <div className="flint-section-actions" data-section-key={key}>
    {conflict ? <SectionConflict rows={conflict} busy={busy} onResolve={keep => editor.resolveSection(key, keep)} /> : <>
      {error && message && <p role="alert" className="flint-alert" tabIndex={-1} data-validation-summary="">
        {t(message)} {controls.ssoUnavailable && <a data-flint-exit href={panelURL('/login')}>{t('Sign in again')}</a>}
      </p>}
      <div className="flint-actions">
        <span role="status">{saving ? t('Saving section…') : !error && message && t(message)}</span>
        <button type="button" className="flint-button flint-button-secondary" disabled={busy || !dirty}
          onClick={() => void editor.saveSection(key)}>{t('Save {title}', { title: group.title ?? '' })}</button>
      </div>
    </>}
  </div>
}
