import type { SectionComparison } from '../shared/sectionFields.ts'
import { TableScroll } from './TableScroll.tsx'
import { useLocale } from './locale.ts'

export function SectionConflict({ rows, busy, useCurrentLabel, keepDraftLabel, onResolve }: {
  rows: SectionComparison[]
  busy?: boolean
  useCurrentLabel?: string
  keepDraftLabel?: string
  onResolve: (keepDraft: boolean) => void
}) {
  const { t } = useLocale()
  return <section role="alert" className="flint-conflict">
    <h2>{t('Section changed')}</h2>
    {rows.length > 0 && <TableScroll>
      <table className="flint-table">
        <thead><tr>
          <th scope="col">{t('Field')}</th><th scope="col">{t('Current value')}</th><th scope="col">{t('Your change')}</th>
        </tr></thead>
        <tbody>{rows.map(row => <tr key={row.key}>
          <th scope="row">{row.label}</th><td>{row.current}</td><td>{row.mine}</td>
        </tr>)}</tbody>
      </table>
    </TableScroll>}
    <div className="flint-actions">
      <button type="button" className="flint-button flint-button-secondary" disabled={busy}
        onClick={() => onResolve(false)}>{useCurrentLabel ?? t('Use current values')}</button>
      {(!rows.length || rows.some(row => !row.locked)) &&
        <button type="button" className="flint-button" disabled={busy}
          onClick={() => onResolve(true)}>{keepDraftLabel ?? t('Keep my changes')}</button>}
    </div>
  </section>
}
