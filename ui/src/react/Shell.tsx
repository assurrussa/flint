import { Head, Link } from '@inertiajs/react'
import { useLayoutEffect, useRef, useState, type ComponentType, type ReactNode } from 'react'
import registry from 'virtual:flint-slots'

import { currentAppearance } from '../shared/appearance.ts'
import type { ErrorProps, ShellProps, SlotProps } from '../shared/contracts.ts'
import { currentLocale, localizedError } from '../shared/locale.ts'
import { closeNavigation, desktopQuery, keyboardModifiesClick, manageNavigation, saveSidebar, sidebarClosed } from '../shared/navigation.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

interface Props extends ShellProps {
  active?: string
  title: string
  children: ReactNode
}

const slots = registry as Record<string, ComponentType<SlotProps>>

function Slot({ entries, props }: { entries?: { id: string }[], props: SlotProps }) {
  return entries?.map(({ id }) => {
    const Component = slots[id]
    return Component && <Component key={id} {...props} data={props.slotProps?.[id]} />
  })
}

export function Shell({ title, children, ...props }: Props) {
  const { t } = useLocale()
  const trigger = useRef<HTMLButtonElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  const [closed, setClosed] = useState(sidebarClosed)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const configured = props.slots ?? {}
  const hasSidebar = !!configured.sidebar?.length

  useLayoutEffect(() => currentAppearance.receive(props.appearance), [props.appearance])
  useLayoutEffect(() => currentLocale.receive(props), [props.locale, props.localeRevision])
  useLayoutEffect(() => {
    const menu = dialog.current
    const button = trigger.current
    if (!menu || !button) return
    const cleanup = manageNavigation(menu, button)
    const onClose = () => setDrawerOpen(false)
    menu.addEventListener('close', onClose)
    return () => {
      menu.removeEventListener('close', onClose)
      cleanup()
    }
  }, [hasSidebar])

  function toggle() {
    if (!window.matchMedia(desktopQuery).matches) {
      dialog.current?.showModal()
      dialog.current?.querySelector<HTMLButtonElement>('.flint-menu-close')?.focus()
      setDrawerOpen(true)
      return
    }
    setClosed(!closed)
    saveSidebar(!closed)
  }

  const triggerLabel = t(closed ? 'Open navigation' : 'Close navigation')
  const footer = <Slot entries={configured.footer} props={props} />
  const sidebar = <Slot entries={configured.sidebar} props={props} />
  return (
    <div className="flint-layout" data-sidebar={hasSidebar && !closed ? 'open' : 'closed'}>
      <Head title={title} />
      {hasSidebar && (
        <aside className="flint-sidebar" id="flint-sidebar">
          <Brand />
          {sidebar}
          <div className="flint-sidebar-footer">{footer}</div>
        </aside>
      )}
      <header className="flint-topbar">
        <div className="flint-topbar-inner">
          {hasSidebar && (
            <>
              <button className="flint-icon-button flint-sidebar-trigger" type="button"
                      aria-labelledby="flint-sidebar-label" title={triggerLabel} aria-controls="flint-sidebar"
                      aria-expanded={!closed} onClick={toggle}>
                <Icon name="sidebar" /><span className="flint-sr-only" id="flint-sidebar-label">{triggerLabel}</span>
              </button>
              <button ref={trigger} className="flint-icon-button flint-menu-trigger" type="button"
                      aria-haspopup="dialog" aria-controls="flint-navigation-dialog" aria-expanded={drawerOpen}
                      aria-label={t('Open navigation')} title={t('Open navigation')} onClick={toggle}>
                <Icon name="menu" />
              </button>
            </>
          )}
          <span className="flint-topbar-title">{title}</span>
          <div className="flint-header-actions"><Slot entries={configured.header} props={props} /></div>
        </div>
      </header>
      {hasSidebar && (
        <dialog id="flint-navigation-dialog" className="flint-menu" aria-label={t('Navigation')} ref={dialog}
                onClick={event => { if (event.target === event.currentTarget) closeNavigation(dialog.current) }}>
          <div className="flint-menu-body">
            <Brand onClose={() => closeNavigation(dialog.current)} />
            <Slot entries={configured.sidebar} props={{ ...props, onNavigate: event => {
              if (!keyboardModifiesClick(event)) closeNavigation(dialog.current, true)
            } }} />
            <div className="flint-sidebar-footer">{footer}</div>
          </div>
        </dialog>
      )}
      <main className="flint-main">
        <Slot entries={configured.breadcrumbs} props={props} />
        {children}
      </main>
      {configured.footer?.length ? <footer className="flint-panel-footer">{footer}</footer> : null}
    </div>
  )
}

function Brand({ onClose }: { onClose?: () => void }) {
  const { t } = useLocale()
  return (
    <div className="flint-brand-row">
      <Link className="flint-brand" href="/admin" onClick={onClose}><span className="flint-brand-mark" aria-hidden="true">F</span>Flint</Link>
      {onClose && (
        <button className="flint-icon-button flint-menu-close" type="button"
                title={t('Close navigation')} aria-label={t('Close navigation')} onClick={onClose}>
          <Icon name="close" />
        </button>
      )}
    </div>
  )
}

export function ErrorPage({ status: directStatus, error, code, errorCode, resetUrl, ...shell }: ErrorProps) {
  const { language, t } = useLocale()
  const status = error?.status ?? directStatus ?? 500
  const message = t(status === 403 ? 'Access denied.' : 'The requested page could not be shown.')
  return (
    <Shell {...shell} title={String(status)}>
      <header className="flint-heading"><h1>{status}</h1></header>
      <section className="flint-panel flint-section">
        <p>{localizedError(language, status === 400 ? '' : message, code ?? errorCode) || message}</p>
        <Link href={resetUrl || '/admin'}>{t(resetUrl ? 'Clear filters' : 'Return to dashboard')}</Link>
      </section>
    </Shell>
  )
}

export function RootPage(props: ShellProps) {
  const { t } = useLocale()
  return (
    <Shell {...props} title={t('Dashboard')} active="/admin">
      <header className="flint-heading"><h1>{t('Dashboard')}</h1></header>
    </Shell>
  )
}

export function ProfilePage(props: ShellProps) {
  const { t } = useLocale()
  const profile = props.profile
  return (
    <Shell {...props} title={t('Profile')} active={profile?.profileUrl}>
      <header className="flint-heading"><h1>{t('Profile')}</h1></header>
      {profile && (
        <section className="flint-panel flint-section flint-profile">
          <dl>
            {profile.name && <><dt>{t('Name')}</dt><dd>{profile.name}</dd></>}
            <dt>{t('Email')}</dt><dd>{profile.email}</dd>
            {profile.role && <><dt>{t('Role')}</dt><dd>{profile.role}</dd></>}
          </dl>
        </section>
      )}
    </Shell>
  )
}
