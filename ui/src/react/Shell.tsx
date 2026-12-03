import { Head, Link } from '@inertiajs/react'
import type { ReactNode } from 'react'

import type { ShellProps } from '../shared/contracts.ts'

interface Props extends ShellProps {
  active?: string
  title: string
  children: ReactNode
}

export function Shell({ active, title, children, navigation = [], homeUrl = '/' }: Props) {
  return (
    <div className="flint-layout">
      <Head title={title} />
      <aside className="flint-sidebar">
        <div className="flint-brand">Flint</div>
        <nav className="flint-nav" aria-label="Administration">
          {navigation.map(link => (
            <Link key={link.url} href={link.url} aria-current={link.url === active ? 'page' : undefined}>
              {link.title}
            </Link>
          ))}
        </nav>
        <a className="flint-home" href={homeUrl}>Back to application</a>
      </aside>
      <main className="flint-main">{children}</main>
    </div>
  )
}

export function ErrorPage({ status, ...shell }: ShellProps & { status: number }) {
  return (
    <Shell {...shell} title={String(status)}>
      <header className="flint-heading"><h1>{status}</h1></header>
      <p>{status === 403 ? 'Access denied.' : 'The requested page could not be shown.'}</p>
    </Shell>
  )
}
