import { Link, router, usePage } from '@inertiajs/react'
import { useState, type FormEvent } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import {
  notificationFeedback, postNotificationPreference, selectedNotificationChannel, type NotificationPreferencesScreen,
} from '../shared/notificationPreferences.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function NotificationPreferencesPage({ notificationPreferences: screen, ...shell }: ShellProps & {
  notificationPreferences: NotificationPreferencesScreen
}) {
  const { t } = useLocale()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const message = notificationFeedback(usePage().flash?.notificationFeedback)

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (busy) return
    setError('')
    postNotificationPreference(router, event.currentTarget, setError, () => setBusy(true), () => setBusy(false))
  }

  return <Shell {...shell} title={t('Notifications')}>
    <header className="flint-heading flint-monitor-heading">
      <h1>{t('Notifications')}</h1>
      <Link href={screen.back} className="flint-button flint-button-secondary">{t('Back to settings')}</Link>
    </header>
    <div className="flint-settings-stack">
      <p className="flint-field-hint">{t('Choose a channel for each notification. Only verified contacts are available.')}</p>
      {error ? <p className="flint-panel flint-section" role="alert">{t(error)}</p> :
        message && <p className="flint-panel flint-section" role="status">{t(message)}</p>}
      {screen.rows.map(row => {
        const current = selectedNotificationChannel(row)
        return <form className="flint-panel flint-form" method="post" action={screen.action} onSubmit={submit} key={row.id}>
          <h2>{row.title}</h2>
          {row.required && <p className="flint-field-hint">{t('Required notification.')}</p>}
          <input name="event" type="hidden" value={row.id} />
          <div className="flint-field">
            <label htmlFor={'flint-notification-' + row.id}>{t('Channel for')} {row.title}</label>
            <select id={'flint-notification-' + row.id} name="channel" required key={current} defaultValue={current}>
              {row.options.map(option => <option key={option.value} value={option.value} disabled={option.unavailable}>{option.label}</option>)}
            </select>
          </div>
          <div><button className="flint-button" type="submit" disabled={busy}>{t('Save')}</button></div>
        </form>
      })}
      {screen.canTest && <form className="flint-panel flint-form" method="post" action={screen.testAction} onSubmit={submit}>
        <h2>{t('Test Telegram')}</h2>
        <p className="flint-field-hint">{t('Send a test only to your verified contact. Regular notifications and sign-in codes are not affected.')}</p>
        <div><button className="flint-button flint-button-secondary" type="submit" disabled={busy}>{t('Send Telegram test')}</button></div>
      </form>}
    </div>
  </Shell>
}
