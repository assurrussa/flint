import { panelURL } from '../shared/panelPath.ts'
import { Head, Link, usePage } from '@inertiajs/react'
import { useLayoutEffect, useRef, useState, type ComponentType, type ReactNode } from 'react'
import registry from 'virtual:flint-slots'

import { receiveDisplay } from '../shared/display.ts'
import { currentAppearance } from '../shared/appearance.ts'
import type { Brand as ProjectBrand, DiagnosticDetails, ErrorProps, ProfilePageProps, ShellProps, SlotProps } from '../shared/contracts.ts'
import { currentLocale, localized, localizedError } from '../shared/locale.ts'
import { closeNavigation, initials, keyboardModifiesClick, manageNavigation, saveSidebar, sidebarClosed } from '../shared/navigation.ts'
import { operationSummary, watchOperationCenter, type OperationCenter } from '../shared/operations.ts'
import '../shared/operations.css'
import { csrfToken } from '../shared/request.ts'
import { Icon } from './Icon.tsx'
import { NotificationBell } from './NotificationBell.tsx'
import { useLocale } from './locale.ts'

interface Props extends ShellProps {
  active?: string
  title: string
  children: ReactNode
  operationsSummary?: OperationCenter
}

const slots = registry as Record<string, ComponentType<SlotProps>>

function Slot({ entries, props }: { entries?: { id: string }[], props: SlotProps }) {
  return entries?.map(({ id }) => {
    const Component = slots[id]
    return Component && <Component key={id} {...props} data={props.slotProps?.[id]} />
  })
}

function OperationIndicator({ center, summary }: { center: OperationCenter, summary?: OperationCenter }) {
  const { t, language } = useLocale()
  const [current, setCurrent] = useState(center)
  useLayoutEffect(() => {
    if (summary) return
    setCurrent(center)
    return watchOperationCenter(center, setCurrent)
  }, [center, !!summary])
  const state = summary ?? current
  const hint = operationSummary(state, language)
  return <Link href={state.url} className="flint-icon-button flint-operations-link"
    aria-label={t('My operations')} aria-description={hint} title={hint}>
    <Icon name="queue" /><span className="flint-operations-label">{t('My operations')}</span>
    {!!state.unread && <strong>{state.unread}</strong>}
    {!state.unread && !!state.active && <span className="flint-operations-active" />}
  </Link>
}

export function Shell({ title, children, operationsSummary, ...props }: Props) {
  const { t } = useLocale()
  const trigger = useRef<HTMLButtonElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  const [closed, setClosed] = useState(sidebarClosed)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const configured = props.slots ?? {}
  const hasSidebar = !!configured.sidebar?.length

  useLayoutEffect(() => receiveDisplay(props), [props.workspace])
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
          <Brand brand={props.brand} href={props.dashboardUrl} expanded={!closed} onToggle={toggleSidebar} />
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
          <div className="flint-header-actions">
            {(props.operationCenter || operationsSummary) &&
              <OperationIndicator center={(props.operationCenter ?? operationsSummary)!} summary={operationsSummary} />}
            <Slot entries={configured.header} props={props} />
            {props.notificationCenter && <NotificationBell center={props.notificationCenter} />}
          </div>
        </div>
      </header>
      {hasSidebar && (
        <dialog id="flint-navigation-dialog" className="flint-menu" aria-label={t('Navigation')} ref={dialog}
                onClick={event => { if (event.target === event.currentTarget) closeNavigation(dialog.current) }}>
          <div className="flint-menu-body">
            <Brand brand={props.brand} href={props.dashboardUrl} onClose={() => closeNavigation(dialog.current)} />
            <Slot entries={configured.sidebar} props={{ ...props, onNavigate: event => {
              if (!keyboardModifiesClick(event)) closeNavigation(dialog.current, true)
            } }} />
            <div className="flint-sidebar-footer">{footer}</div>
          </div>
        </dialog>
      )}
      <main className="flint-main">
        {props.layoutNotice && <div className="flint-layout-notice">
          <strong>{props.layoutNotice.text}</strong>
          <div className="flint-actions">
            <a className="flint-button flint-button-secondary" href={props.layoutNotice.linkUrl}>{props.layoutNotice.linkLabel}</a>
          </div>
        </div>}
        <Slot entries={configured.breadcrumbs} props={props} />
        {children}
      </main>
      {configured.footer?.length ? <footer className="flint-panel-footer">{footer}</footer> : null}
    </div>
  )
}

function Brand({ brand, href, expanded, onToggle, onClose }: { brand?: ProjectBrand, href?: string, expanded?: boolean, onToggle?: () => void, onClose?: () => void }) {
  const { t } = useLocale()
  const toggleLabel = t(expanded ? 'Close navigation' : 'Open navigation')
  return (
    <div className="flint-brand-row">
      <Link className="flint-brand" href={href || panelURL()} title={brand?.name || 'Flint'}
            onClick={event => { if (!keyboardModifiesClick(event.nativeEvent)) onClose?.() }}>
        {brand?.logoLightUrl || brand?.logoDarkUrl ? <>
          <img className="brand-logo brand-logo-light" src={brand.logoLightUrl || brand.logoDarkUrl} alt="" />
          <img className="brand-logo brand-logo-dark" src={brand.logoDarkUrl || brand.logoLightUrl} alt="" />
        </> : brand?.logoUrl ? <img className="brand-logo" src={brand.logoUrl} alt="" />
          : <span className="flint-brand-mark" aria-hidden="true">{[...(brand?.name || 'Flint')][0]}</span>}
        <span>{brand?.name || 'Flint'}</span>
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
        <Link href={resetUrl || shell.dashboardUrl || panelURL('/')}>{t(resetUrl ? 'Clear filters' : 'Return to dashboard')}</Link>
      </section>
    </Shell>
  )
}

export function RootPage(props: ShellProps) {
  const { t } = useLocale()
  return (
    <Shell {...props} title={t('Dashboard')} active={panelURL()}>
      <header className="flint-heading"><h1>{t('Dashboard')}</h1></header>
    </Shell>
  )
}

export function ProfilePage({ profileForm, ...props }: ProfilePageProps) {
  const { t, language } = useLocale()
  const profile = props.profile
  return (
    <Shell {...props} title={t('Profile')} active={profile?.profileUrl}>
      <header className="flint-heading"><h1>{t('Profile')}</h1></header>
      {profile && (
        <div className="flint-profile">
          <section className="flint-panel flint-profile-header">
            <span className="flint-avatar flint-profile-avatar" aria-hidden="true">
              {profile.avatarUrl ? <img src={profile.avatarUrl} alt="" /> : initials(profile.name, profile.email)}
            </span>
            <div className="flint-profile-identity">
              <h2>{profile.name || profile.email}</h2>
              {profile.name && profile.name !== profile.email && <p>{profile.email}</p>}
            </div>
            {profile.settingsUrl && <Link className="flint-button flint-button-secondary" href={profile.settingsUrl}>
              <Icon name="settings" />{t('Settings')}
            </Link>}
          </section>
          <div className="flint-profile-cards">
            <section className="flint-panel flint-section">
              <h2>{t('Contact information')}</h2>
              <dl><dt>{t('Email')}</dt><dd>{profile.email}</dd></dl>
              {profileForm ? (
                <form className="flint-account-form flint-profile-edit" action={profileForm.url} method="post">
                  <input name="_token" type="hidden" value={csrfToken()} />
                  {profileForm.fields.map(field => {
                    const errorID = 'profile-error-' + field.key
                    return <div key={field.key}>
                      <label>{localized(language, field.label, field.labels)}
                        <input name={field.key} required={field.required} defaultValue={field.value}
                               autoComplete={field.key === 'name' ? 'name' : undefined}
                               aria-invalid={!!field.error} aria-describedby={field.error ? errorID : undefined} />
                      </label>
                      {field.error && <p className="flint-field-error" id={errorID} role="alert">{field.error}</p>}
                    </div>
                  })}
                  <button type="submit" className="flint-button">{t('Save profile')}</button>
                </form>
              ) : profile.editUrl && <details className="flint-profile-edit">
                <summary>{t('Edit profile')}</summary>
                <form className="flint-account-form" action={profile.editUrl} method="post">
                  <input name="_token" type="hidden" value={csrfToken()} />
                  <label>{t('Display name')}<input name="name" required autoComplete="name" defaultValue={profile.name === profile.email ? '' : profile.name} /></label>
                  <button type="submit" className="flint-button">{t('Save name')}</button>
                </form>
              </details>}
            </section>
            {(profile.roles?.length || profile.role) ? <section className="flint-panel flint-section">
              <h2>{t('Account information')}</h2>
              <dl><dt>{t('Role')}</dt><dd>
                <ul className="flint-role-list">
                  {profile.role && <li>{t(profile.role)}</li>}
                  {profile.roles?.map(role => <li key={JSON.stringify(role)}>{role.name}{role.scope && <small>{role.scope}</small>}</li>)}
                </ul>
              </dd></dl>
            </section> : null}
          </div>
        </div>
      )}
    </Shell>
  )
}
