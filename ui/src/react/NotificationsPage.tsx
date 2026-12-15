import { useMemo, useSyncExternalStore } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import { createInbox } from '../shared/inbox.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { NotificationHistory, NotificationList } from './NotificationBell.tsx'
import { Shell } from './Shell.tsx'

export function NotificationsPage(props: ShellProps) {
  const { t } = useLocale()
  const controller = useMemo(() => createInbox(props.notificationCenter, true), [props.notificationCenter])
  const state = useSyncExternalStore(controller.subscribe, controller.getState)
  return <NotificationHistory.Provider value={controller}>
    <Shell {...props} title={t('Notifications')}>
      <header className="flint-heading flint-inbox-title">
        <h1>{t('Notifications')}</h1>
        {!state.denied && <button type="button" className="flint-button flint-button-secondary" disabled={state.history.loading || state.saving}
          onClick={() => void controller.reload('history')}><Icon name="refresh" />{t('Refresh')}</button>}
      </header>
      <section className="flint-panel flint-inbox-history">
        <NotificationList controller={controller} view="history" />
      </section>
    </Shell>
  </NotificationHistory.Provider>
}
