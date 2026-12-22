import { lazy, Suspense } from 'react'
const Assistant = lazy(async () => ({ default: (await import('./Assistant.tsx')).Assistant }))
import { panelURL } from '../shared/panelPath.ts'
import { Head, Link, usePage } from '@inertiajs/react'
import { useContext, useLayoutEffect, useRef, useState, type ReactNode } from 'react'

import { receiveDisplay } from '../shared/display.ts'
import { currentAppearance } from '../shared/appearance.ts'
import type { Brand as ProjectBrand, DiagnosticDetails, ErrorProps, ShellProps } from '../shared/contracts.ts'
import { registerIcons } from '../shared/icons.ts'
import { currentLocale, localizedError } from '../shared/locale.ts'
import {
  closeDisclosure, closeNavigation, handleDisclosure, keyboardModifiesClick, localizedHeaderLinks, manageNavigation, headerGroups, observeShell, saveSidebar, sidebarClosed, sidebarStorageKey,
} from '../shared/navigation.ts'
import type { OperationCenter } from '../shared/operations.ts'
import type { Inspection } from '../shared/inspector.ts'
import { InlineInspection, Inspector } from './Inspector.tsx'
import { Icon } from './Icon.tsx'
import { SlotOutlet } from './SlotOutlet.tsx'
import { useLocale } from './locale.ts'

interface Props extends ShellProps {
  active?: string
  title: string
  children: ReactNode
  operationsSummary?: OperationCenter
}

export function Shell({ title, children, operationsSummary, ...props }: Props) {
  if (props.icons) registerIcons(props.icons)
  const { t } = useLocale()
  const page = usePage()
  const inspection = useContext(InlineInspection) ? undefined : page.flash?.flintInspector as Inspection | undefined
  const trigger = useRef<HTMLButtonElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  const sidebarKey = sidebarStorageKey(props.workspace)
  const [closed, setClosed] = useState(() => sidebarClosed(sidebarKey))
  const [drawerOpen, setDrawerOpen] = useState(false)
  const configured = props.slots ?? {}
  const bar = useRef<HTMLElement>(null)
  const [narrow, setNarrow] = useState(() => window.innerWidth < 640)
  const header = headerGroups(configured.header, narrow)
  useLayoutEffect(() => {
    if (bar.current) return observeShell(bar.current, setNarrow, setClosed, sidebarKey)
  }, [sidebarKey])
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
    saveSidebar(!closed, sidebarKey)
  }

  function openDrawer() {
    dialog.current?.showModal()
    dialog.current?.querySelector<HTMLButtonElement>('.flint-menu-close')?.focus()
    setDrawerOpen(true)
  }

  const sidebarState = hasSidebar ? closed ? 'compact' : 'open' : 'none'
  const footer = <SlotOutlet entries={configured.footer} props={props} />
  return (
    <div className="flint-layout" data-sidebar={sidebarState}>
      <Head title={title} />
      {hasSidebar && (
        <aside className="flint-sidebar" id="flint-sidebar">
          <Brand brand={props.brand} href={props.dashboardUrl} expanded={!closed} onToggle={toggleSidebar} />
          <SlotOutlet entries={configured.sidebar} props={{ ...props, sidebarCollapsed: closed }} />
          <div className="flint-sidebar-footer">{footer}</div>
        </aside>
      )}
      <header className="flint-topbar" ref={bar}>
        <div className="flint-topbar-inner">
          {hasSidebar && (
            <button ref={trigger} className="flint-icon-button flint-menu-trigger" type="button"
                    aria-haspopup="dialog" aria-controls="flint-navigation-dialog" aria-expanded={drawerOpen}
                    aria-label={t('Open navigation')} title={t('Open navigation')} onClick={openDrawer}>
              <Icon name="menu" />
            </button>
          )}
          {!hasSidebar && !configured.header?.length && !props.headerLinks?.length && <span className="flint-topbar-title">{title}</span>}
          {hasSidebar && <span className="flint-topbar-brand" title={props.brand?.name}>{props.brand?.name || 'Flint'}</span>}
          <div className="flint-header-actions">
            {props.assistant && <Suspense fallback={null}><Assistant key={JSON.stringify(props.assistant)} config={props.assistant} /></Suspense>}
            {header.map(({ key, entries }) => {
              if (key !== 'links') return <SlotOutlet key={key} entries={entries} props={{ ...props, operationsSummary }} />
              if (!props.headerLinks?.length && !entries.length) return null
              return <HeaderLinks key={key} links={props.headerLinks ?? []} narrow={narrow}>
                <SlotOutlet entries={entries} props={props} />
              </HeaderLinks>
            })}
          </div>
        </div>
      </header>
      {hasSidebar && (
        <dialog id="flint-navigation-dialog" className="flint-menu" aria-label={t('Navigation')} ref={dialog}
                onClick={event => { if (event.target === event.currentTarget) closeNavigation(dialog.current) }}>
          <div className="flint-menu-body">
            <Brand brand={props.brand} href={props.dashboardUrl} onClose={() => closeNavigation(dialog.current)} />
            <SlotOutlet entries={configured.sidebar} props={{ ...props, onNavigate: event => {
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
        <SlotOutlet entries={configured.breadcrumbs} props={props} />
        {inspection?.header && <Inspector report={inspection} position="header" />}
        {children}
        {inspection?.footer && <Inspector report={inspection} position="footer" />}
      </main>
      {configured.footer?.length ? <footer className="flint-panel-footer">{footer}</footer> : null}
    </div>
  )
}

function HeaderLinks({ links, narrow, children }: { links: NonNullable<ShellProps['headerLinks']>, narrow: boolean, children: ReactNode }) {
  const { language, t } = useLocale()
  const menu = useRef<HTMLDetailsElement>(null)
  useLayoutEffect(() => {
    if (menu.current) return handleDisclosure(menu.current)
  }, [])
  const items = localizedHeaderLinks(links, language)
  const link = (item: typeof items[number], inline = false) => (
    <Link key={item.id} data-header-link={item.id} href={item.url} title={item.tooltip ? undefined : item.label} data-flint-tooltip={item.tooltip}
      className={inline ? 'flint-icon-button' : undefined}
      onClick={() => closeDisclosure(menu.current)}>
      {item.icon && <Icon name={item.icon} />}
      <span>{item.label}</span>
      {item.count !== undefined && <strong>{item.count}</strong>}
    </Link>
  )
  const label = t(narrow ? 'Quick links and preferences' : 'Quick links')
  return <nav className="flint-header-links" aria-label={label}>
    {!!items.length && link(items[0], true)}
    <details ref={menu} className={narrow ? 'flint-utilities' : undefined}>
      <summary className="flint-icon-button" aria-label={label} title={label}><Icon name="more" /></summary>
      <div className="flint-header-menu">
        {items.map(item => link(item))}
        {narrow && <div className="flint-utility-content">{children}</div>}
      </div>
    </details>
  </nav>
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
  const login = status === 503 && error?.loginUrl
  const message = t(status === 403 ? 'Access denied.' : 'The requested page could not be shown.')
  return (
    <Shell {...shell} title={String(status)}>
      <header className="flint-heading"><h1>{login ? t('We could not verify your SSO session.') : status}</h1></header>
      <section className="flint-panel flint-section">
        <p>{login ? t('Try again in a moment. If this continues, sign in again.')
          : localizedError(language, status === 400 ? '' : message, code ?? errorCode) || message}</p>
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
        {login ? <div className="flint-actions">
          {error?.retryUrl && <a className="flint-button flint-button-secondary" href={error.retryUrl}>{t('Retry')}</a>}
          <a className="flint-button" href={login}>{t('Sign in again')}</a>
        </div> : <Link className="flint-link-back" href={resetUrl || shell.dashboardUrl || panelURL('/')}>{t(resetUrl ? 'Clear filters' : 'Return to dashboard')}</Link>}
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
