import { Head, Link, usePage } from '@inertiajs/react'
import { useLayoutEffect, useRef, useState, type ComponentType, type ReactNode } from 'react'
import registry from 'virtual:flint-slots'

import { currentAppearance } from '../shared/appearance.ts'
import type { DiagnosticDetails, ErrorProps, ShellProps, SlotProps } from '../shared/contracts.ts'
import { currentLocale, localizedError } from '../shared/locale.ts'
import { closeNavigation, keyboardModifiesClick, manageNavigation, saveSidebar, sidebarClosed } from '../shared/navigation.ts'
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
  useLayoutEffect(() => currentLocale.receive(props), [props.locale, props.localeRevision, props.feedbackMessages])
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

  function toggleSidebar() {
    setClosed(!closed)
    saveSidebar(!closed)
  }

  function openDrawer() {
    dialog.current?.showModal()
    dialog.current?.querySelector<HTMLButtonElement>('.flint-menu-close')?.focus()
    setDrawerOpen(true)
  }

  const sidebarState = hasSidebar ? closed ? 'compact' : 'open' : 'none'
  const footer = <Slot entries={configured.footer} props={props} />
  return (
    <div className="flint-layout" data-sidebar={sidebarState}>
      <Head title={title} />
      {hasSidebar && (
        <aside className="flint-sidebar" id="flint-sidebar">
          <Brand expanded={!closed} onToggle={toggleSidebar} />
          <Slot entries={configured.sidebar} props={{ ...props, sidebarCollapsed: closed }} />
          <div className="flint-sidebar-footer">{footer}</div>
        </aside>
      )}
      <header className="flint-topbar">
        <div className="flint-topbar-inner">
          {hasSidebar && (
            <button ref={trigger} className="flint-icon-button flint-menu-trigger" type="button"
                    aria-haspopup="dialog" aria-controls="flint-navigation-dialog" aria-expanded={drawerOpen}
                    aria-label={t('Open navigation')} title={t('Open navigation')} onClick={openDrawer}>
              <Icon name="menu" />
            </button>
          )}
          {!hasSidebar && !configured.header?.length && <span className="flint-topbar-title">{title}</span>}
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

function Brand({ expanded, onToggle, onClose }: { expanded?: boolean, onToggle?: () => void, onClose?: () => void }) {
  const { t } = useLocale()
  const toggleLabel = t(expanded ? 'Close navigation' : 'Open navigation')
  return (
    <div className="flint-brand-row">
      <Link className="flint-brand" href="/admin"
            onClick={event => { if (!keyboardModifiesClick(event.nativeEvent)) onClose?.() }}>
        <span className="flint-brand-mark" aria-hidden="true">F</span><span>Flint</span>
      </Link>
      {onToggle && (
        <button className="flint-icon-button flint-sidebar-trigger" type="button" aria-label={toggleLabel}
                title={toggleLabel} aria-expanded={expanded} aria-controls="flint-sidebar" onClick={onToggle}>
          <Icon name="sidebar" />
        </button>
      )}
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
  const diagnostic = usePage().flash.flintDiagnostic as DiagnosticDetails | undefined
  const status = error?.status ?? directStatus ?? 500
  const message = t(status === 403 ? 'Access denied.' : 'The requested page could not be shown.')
  return (
    <Shell {...shell} title={String(status)}>
      <header className="flint-heading"><h1>{status}</h1></header>
      <section className="flint-panel flint-section">
        <p>{localizedError(language, status === 400 ? '' : message, code ?? errorCode) || message}</p>
        {error?.requestId && <p>{t('Request ID')} <code>{error.requestId}</code></p>}
        {diagnostic && (
          <details className="flint-technical-details" data-flint-diagnostic>
            <summary>{t('Technical details')}</summary>
            <dl>
              <dt>{t('Operation')}</dt><dd>{diagnostic.operation}</dd>
              <dt>{t('Error code')}</dt><dd>{diagnostic.code}</dd>
            </dl>
            <p>{diagnostic.reason}</p>
          </details>
        )}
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
