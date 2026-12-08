import { Link, router, usePage } from '@inertiajs/react'
import { useState, type FormEvent } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import { invitationLabels, postInvitation, type InvitationSettingsScreen } from '../shared/invitationSettings.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function InvitationSettingsPage({ invitationSettings: screen, ...shell }: ShellProps & {
  invitationSettings: InvitationSettingsScreen
}) {
  const { t } = useLocale()
  const [busy, setBusy] = useState(false)
  const labels = invitationLabels(screen.recovery)
  const feedback = usePage().flash?.invitationFeedback

  function submit(event: FormEvent<HTMLFormElement>, key: 'email' | 'id') {
    event.preventDefault()
    if (busy) return
    setBusy(true)
    postInvitation(router, event.currentTarget, key, () => setBusy(false))
  }

  return <Shell {...shell} title={t(labels.title)}>
    <header className="flint-heading flint-monitor-heading">
      <h1>{t(labels.title)}</h1>
      <Link href={screen.back} className="flint-button flint-button-secondary">{t('Back to settings')}</Link>
    </header>
    <div className="flint-invitation-settings">
      {typeof feedback === 'string' && <p className="flint-panel flint-section" role="status">{t(feedback)}</p>}
      {!screen.recovery && <form className="flint-panel flint-form" method="post" action={screen.action} onSubmit={e => submit(e, 'email')}>
        <p className="flint-field-hint">{t('Invitations expire after 24 hours. Roles can be assigned after acceptance.')}</p>
        <div className="flint-field">
          <label htmlFor="flint-invitation-email">{t('Email')}</label>
          <input id="flint-invitation-email" name="email" type="email" required maxLength={254} autoComplete="off" />
        </div>
        <div><button className="flint-button" disabled={busy} type="submit">{t('Send invitation')}</button></div>
      </form>}
      <section className="flint-panel flint-section" aria-label={t(labels.list)}>
        {!screen.recovery && <h2>{t(labels.list)}</h2>}
        {screen.unavailable ? <p role="status">{t('Pending invitations could not be loaded.')}</p> :
          screen.rows.length ? <div className="flint-table-wrap"><table className="flint-table">
            <thead><tr><th scope="col">{t('Email')}</th><th scope="col">{t('Actions')}</th></tr></thead>
            <tbody>{screen.rows.map(row => <tr key={row.id}><td>{row.email}</td><td>
              <form method="post" action={screen.rowAction} onSubmit={e => submit(e, 'id')}>
                <input name="id" type="hidden" value={row.id} />
                <button className="flint-button flint-button-secondary" disabled={busy} type="submit">{t(labels.rowAction)}</button>
              </form>
            </td></tr>)}</tbody>
          </table></div> : <p>{t(labels.empty)}</p>}
      </section>
    </div>
  </Shell>
}
