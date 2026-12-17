import { Link, router } from '@inertiajs/react'
import { useState } from 'react'
import { DataGrid } from '../datagrid/react/DataGrid.tsx'
import type { ShellProps } from '../shared/contracts.ts'
import { auditInvalidField, auditPeriod, secondaryAuditFilter, auditFilterError, auditFilters, auditGrid, auditQuery, auditSuggestions, type AuditLog } from '../shared/history.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'
import '../shared/list.css'
import '../shared/history.css'

export function AuditLogPage({ audit, ...shell }: ShellProps & { audit: AuditLog }) {
  const { language, t } = useLocale()
  const [error, setError] = useState('')
  const [values, setValues] = useState(audit.filters ?? {})
  const [expanded, setExpanded] = useState(false)
  const count = auditFilters.filter(([key]) => secondaryAuditFilter(key) && values[key]?.trim()).length
  const period = auditPeriod(values, language)
  return <Shell {...shell} title={t('Audit log')}>
    <header className="flint-heading"><h1>{t('Audit log')}</h1></header>
    <section className="flint-panel flint-list flint-audit" aria-label={t('Audit log')}>
      <form className="flint-audit-filters" role="search" aria-label={t('Filters')} onInput={event => { setError(''); setValues(auditQuery(event.currentTarget)) }} onSubmit={event => {
        event.preventDefault()
        const query = auditQuery(event.currentTarget)
        const problem = auditFilterError(query)
        setError(problem)
        if (!problem) router.get(audit.url, query)
        else event.currentTarget.querySelector<HTMLInputElement>('#audit-' + auditInvalidField(query))?.focus()
      }}>
        {audit.databases ? <div className="flint-field">
          <label htmlFor="audit-database">{t('Journal database')}</label>
          <select id="audit-database" name="database" defaultValue={audit.database} key={audit.database}>
            {audit.databases.map(item => <option key={item.key} value={item.key}>{item.label}</option>)}
          </select>
        </div> : audit.database && <input type="hidden" name="database" value={audit.database} />}
        {auditFilters.map(([key, label]) => <div key={key} className="flint-field" hidden={!expanded && secondaryAuditFilter(key)}>
          <label htmlFor={'audit-' + key}>{t(label)}</label>
          <input id={'audit-' + key} name={key} type={key === 'from' || key === 'until' ? 'date' : 'text'}
            aria-invalid={!!error && auditInvalidField(values) === key || undefined}
            aria-describedby={error && auditInvalidField(values) === key ? 'audit-error' : undefined}
            list={key === 'source' || key === 'outcome' ? 'audit-options-' + key : undefined}
            placeholder={key === 'actor' ? 'flint-admin/42' : undefined}
            defaultValue={audit.filters?.[key] ?? ''} />
        </div>)}
        {['source', 'outcome'].map(key => <datalist key={key} id={'audit-options-' + key}>
          {auditSuggestions(key, language)?.map(option => <option key={option.value} {...option} />)}
        </datalist>)}
        <div className="flint-actions">
          <button type="button" className="flint-button flint-button-secondary" aria-expanded={expanded}
            onClick={() => setExpanded(!expanded)}>{t('More filters')}{count ? ' (' + count + ')' : ''}</button>
          <button type="submit" className="flint-button">{t('Filter')}</button>
          <Link className="flint-button flint-button-secondary" href={audit.database ? audit.url + '?database=' + encodeURIComponent(audit.database) : audit.url}>{t('Reset')}</Link>
        </div>
        {period && <p className="flint-field-hint">{t('Local time')} · {period}</p>}
        {error && <p id="audit-error" role="alert">{t(error)}</p>}
      </form>
      <DataGrid {...auditGrid(audit, language)} />
      {audit.next && <nav className="flint-pagination" aria-label={t('Pagination')}>
        <Link href={audit.next} className="flint-button flint-button-secondary">{t('Next')}</Link>
      </nav>}
    </section>
  </Shell>
}
