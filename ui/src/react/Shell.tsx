import { Head, Link } from '@inertiajs/react'
import { useLayoutEffect, useRef, type MouseEvent, type ReactNode } from 'react'

import { currentAppearance } from '../shared/appearance.ts'
import type { ErrorProps, NavigationLink, ShellProps } from '../shared/contracts.ts'
import { closeNavigation, manageNavigation } from '../shared/navigation.ts'
import { ModeSelect } from './ModeSelect.tsx'

interface Props extends ShellProps {
  active?: string
  title: string
  children: ReactNode
}

function Navigation({ active, navigation, homeUrl, select }: {
  active?: string
  navigation: NavigationLink[]
  homeUrl: string
  select?: (event: MouseEvent) => void
}) {
  return (
    <nav className="flint-nav" aria-label="Administration">
      {navigation.map(link => (
        <Link key={link.url} href={link.url} onClick={select} aria-current={link.url === active ? 'page' : undefined}>
          {link.title}
        </Link>
      ))}
      <a className="flint-home" href={homeUrl}>Back to application</a>
    </nav>
  )
}

export function Shell({ active, title, children, navigation = [], homeUrl = '/', appearance }: Props) {
  const trigger = useRef<HTMLButtonElement>(null)
  const dialog = useRef<HTMLDialogElement>(null)
  useLayoutEffect(() => currentAppearance.receive(appearance), [appearance])
  useLayoutEffect(() => {
    if (dialog.current && trigger.current) return manageNavigation(dialog.current, trigger.current)
  }, [])
  const nav = { active, navigation, homeUrl }
  return (
    <div className="flint-layout">
      <Head title={title} />
      <aside className="flint-sidebar">
        <div className="flint-brand-row"><Link className="flint-brand" href="/admin">Flint</Link></div>
        <Navigation {...nav} />
      </aside>
      <header className="flint-topbar">
        <div className="flint-topbar-inner">
          <button className="flint-button flint-button-secondary flint-menu-trigger" type="button" ref={trigger}
                  aria-haspopup="dialog" onClick={() => dialog.current?.showModal()}>
            <span aria-hidden="true">☰</span><span className="flint-sr-only">Open navigation</span>
          </button>
          <span className="flint-topbar-title">{title}</span>
          {appearance && <ModeSelect label="Color mode" />}
        </div>
      </header>
      <dialog className="flint-menu" aria-label="Navigation" ref={dialog}>
        <div className="flint-brand-row">
          <span className="flint-brand">Flint</span>
          <button className="flint-menu-close" type="button" onClick={() => closeNavigation(dialog.current)}>
            Close navigation
          </button>
        </div>
        <Navigation {...nav} select={event => {
          if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
          closeNavigation(dialog.current, !event.currentTarget.hasAttribute('aria-current'))
        }} />
      </dialog>
      <main className="flint-main">{children}</main>
    </div>
  )
}

export function ErrorPage({ status: directStatus, error, ...shell }: ErrorProps) {
  const status = error?.status ?? directStatus ?? 500
  return (
    <Shell {...shell} title={String(status)}>
      <header className="flint-heading"><h1>{status}</h1></header>
      <section className="flint-panel flint-section">
        <p>{status === 403 ? 'Access denied.' : 'The requested page could not be shown.'}</p>
        <Link href="/admin">Return to dashboard</Link>
      </section>
    </Shell>
  )
}
