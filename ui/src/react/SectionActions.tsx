import type { FieldGroup } from '../shared/presentation.ts'
import type { FormEditor } from '../shared/repeater.ts'
import { useLocale } from './locale.ts'

export function SectionActions({ group, editor }: { group: FieldGroup, editor: FormEditor }) {
  const { t } = useLocale()
  const controls = group.controls
  if (!controls) return null
  const { key, conflict, busy, saving, dirty, message, error } = controls
  return <div className="flint-section-actions" data-section-key={key}>
    {conflict ? <section role="alert" className="flint-conflict">
      <h2>{t('Section changed')}</h2>
      <div className="flint-table-wrap">
        <table className="flint-table">
          <thead><tr>
            <th scope="col">{t('Field')}</th><th scope="col">{t('Current value')}</th><th scope="col">{t('Your change')}</th>
          </tr></thead>
          <tbody>{conflict.map(row => <tr key={row.key}>
            <th scope="row">{row.label}</th><td>{row.current}</td><td>{row.mine}</td>
          </tr>)}</tbody>
        </table>
      </div>
      <div className="flint-actions">
        <button type="button" className="flint-button flint-button-secondary" disabled={busy}
          onClick={() => editor.resolveSection(key, false)}>{t('Use current values')}</button>
        <button type="button" className="flint-button" disabled={busy}
          onClick={() => editor.resolveSection(key, true)}>{t('Keep my changes')}</button>
      </div>
    </section> : <>
      {error && message && <p role="alert" className="flint-alert">{t(message)}</p>}
      <div className="flint-actions">
        <span role="status">{saving ? t('Saving section…') : !error && message && t(message)}</span>
        <button type="button" className="flint-button flint-button-secondary" disabled={busy || !dirty}
          onClick={() => void editor.saveSection(key)}>{t('Save {title}', { title: group.title ?? '' })}</button>
      </div>
    </>}
  </div>
}
