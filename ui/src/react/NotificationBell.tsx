import { Link } from '@inertiajs/react'
import { createContext, useContext, useLayoutEffect, useMemo, useRef, useSyncExternalStore } from 'react'

import { createInbox, focusInbox, type InboxController, type InboxView, type NotificationCenter } from '../shared/inbox.ts'
import '../shared/inbox.css'
import { compactTime, monitorTime } from '../shared/monitor.ts'
import { closeDisclosure, handleDisclosure } from '../shared/navigation.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export const NotificationHistory = createContext<InboxController | undefined>(undefined)

export function NotificationBell({ center }: { center: NotificationCenter }) {
  const { t } = useLocale()
  const details = useRef<HTMLDetailsElement>(null)
  const history = useContext(NotificationHistory)
  const controller = useMemo(() => history ?? createInbox(center), [history, center])
  const { unread } = useSyncExternalStore(controller.subscribe, controller.getState)
  const hint = t('Unread notifications · {count}', { count: unread })
  useLayoutEffect(controller.start, [controller])
  useLayoutEffect(() => {
    const element = details.current!
    element.open = false
    return handleDisclosure(element)
  }, [controller])

  return <details ref={details} className="flint-inbox" onToggle={event => controller.toggle(event.currentTarget.open)}>
    <summary className="flint-icon-button" role="button" aria-label={t('Notifications')} aria-description={hint} title={hint}>
      <Icon name="bell" />
      {!!unread && <strong aria-hidden="true"><span className="flint-sr-only">{unread}</span></strong>}
    </summary>
    <div className="flint-inbox-popover">
      <div className="flint-inbox-heading">
        <strong>{t('Notifications')}{!!unread && <span title={hint}><span className="flint-sr-only">{' ' + t('Unread') + ' '}</span>{unread}</span>}</strong>
        <Link href={center.url} onClick={() => closeDisclosure(details.current)}>{t('All notifications')}</Link>
      </div>
      <NotificationList controller={controller} view="preview" />
    </div>
  </details>
}

export function NotificationList({ controller, view }: { controller: InboxController, view: InboxView }) {
  const { language, t } = useLocale()
  const state = useSyncExternalStore(controller.subscribe, controller.getState)
  const { page, loading, error } = state[view]
  const history = view === 'history'
  const busy = !!loading || state.saving
  if (state.denied) return <p className="flint-inbox-message" role="alert">{t(state.denied)}</p>

  return <div aria-busy={busy} className="flint-inbox-feed" tabIndex={-1} onClickCapture={focusInbox}>
    <div className="flint-inbox-tools">
      {history && <div className="flint-inbox-filters" role="group" aria-label={t('Notifications')}>
        <button type="button" aria-pressed={!state.unreadOnly} disabled={busy} onClick={() => void controller.filter(false)}>{t('All')}</button>
        <button type="button" aria-pressed={state.unreadOnly} disabled={busy} onClick={() => void controller.filter(true)}>{t('Unread')}</button>
      </div>}
      {page?.readAllUrl && page.unread > 0 && <button className="flint-inbox-action" type="button" disabled={busy}
        onClick={() => void controller.mark(view)}><Icon name="check" />{t('Mark all as read')}</button>}
    </div>
    {error && <p className="flint-inbox-message" role="alert">{t(error)}{' '}
      <button type="button" className="flint-inbox-action" onClick={() => void controller.reload(view)}>{t('Retry')}</button>
    </p>}
    {loading && !page && <p className="flint-inbox-message" role="status">{t('Loading notifications…')}</p>}
    {page && (page.items.length ? <ul className="flint-inbox-list">
      {page.items.map(item => <li key={item.id} data-unread={!item.readAt}>
        <div className="flint-inbox-content">
          <h2>{item.url ? <Link href={item.url}>{item.title}</Link> : item.title}</h2>
          <p>{item.message}</p>
          <time dateTime={item.createdAt} title={monitorTime(item.createdAt, true, language)}>
            <span aria-hidden="true">{compactTime(item.createdAt, language)}</span>
            <span className="flint-sr-only">{monitorTime(item.createdAt, true, language)}</span>
          </time>
        </div>
        {!item.readAt && <button className="flint-inbox-action" type="button" disabled={busy} aria-description={item.title}
          onClick={() => void controller.mark(view, item)}><Icon name="check" />{t('Mark as read')}</button>}
      </li>)}
    </ul> : <p className="flint-inbox-message" role="status">
      <Icon name="bell" />{t(history && state.unreadOnly ? 'No unread notifications.' : 'No notifications yet.')}
    </p>)}
    {history && (state.previous || page?.next) && <div className="flint-actions flint-inbox-paging">
      <button type="button" className="flint-button flint-button-secondary" disabled={busy || !state.previous}
        onClick={() => void controller.previous()}>{t('Previous')}</button>
      <button type="button" className="flint-button flint-button-secondary" disabled={busy || !page?.next}
        onClick={() => void controller.next()}>{t('Next')}</button>
    </div>}
  </div>
}
