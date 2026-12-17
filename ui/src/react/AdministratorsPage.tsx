import { useState } from 'react'
import { administratorRoleKey, matchingAdministrators, type LocalAdministrator } from '../shared/administrators.ts'
import '../shared/access.css'
import type { ShellProps } from '../shared/contracts.ts'
import { Shell } from './Shell.tsx'
import { useLocale } from './locale.ts'
import { Input } from './Controls.tsx'

export function AdministratorsPage({ administrators, ...shell }: ShellProps & { administrators: LocalAdministrator[] }) {
  const { t } = useLocale()
  const [search, setSearch] = useState('')
  const matches = matchingAdministrators(administrators, search)
  return <Shell {...shell} title={t('Administrators')}>
    <header className="flint-heading"><h1>{t('Administrators')}</h1></header>
    <div className="flint-access">
      <section className="flint-panel flint-section" aria-label={t('Administrators')}>
        <p className="flint-access-hint">{t('Local Flint accounts and their role assignments.')}</p>
        {!!administrators.length && <Input type="search" aria-label={t('Search administrators')} placeholder={t('Search administrators')}
          value={search} onChange={event => setSearch(event.currentTarget.value)} />}
        {matches.length === 0 ? <p role="status">{t(administrators.length ? 'No results for this search.' : 'No administrators.')}</p> :
          <ul>{matches.map(account => <li key={account.id}>
            <div>
              <strong>{account.displayName || account.email}</strong>
              {account.owner && <span className="flint-access-owner">{t('Owner')}</span>}
              {account.displayName && <small>{account.email}</small>}
              <small><code>flint-admin/{account.id}</code> · {t(account.member ? 'RBAC member' : 'No RBAC membership')}</small>
            </div>
            <div>
              {account.roles?.length ? account.roles.map(role =>
                <small key={administratorRoleKey(role)}>{role.name || role.id} · {role.scope.kind ? role.scope.kind + '/' + role.scope.id : t('Entire panel')}</small>,
              ) : <small>{t('No role assignments.')}</small>}
            </div>
          </li>)}</ul>}
      </section>
    </div>
  </Shell>
}
