import { Link } from '@inertiajs/react'

import { appearanceURL } from '../shared/appearance.ts'
import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import { Shell } from './Shell.tsx'

export function DashboardPage({ resources, ...shell }: ShellProps & { resources: NavigationLink[] }) {
  return (
    <Shell {...shell} title="Dashboard" active="/admin">
      <header className="flint-heading">
        <h1>Dashboard</h1>
        <Link className="flint-button flint-button-secondary" href={appearanceURL}>Appearance settings</Link>
      </header>
      <section className="flint-panel flint-section" aria-labelledby="resources-heading">
        <h2 id="resources-heading">Resources</h2>
        {resources.length ? (
          <ul className="flint-dashboard-list">
            {resources.map(resource => (
              <li key={resource.url}>
                <Link href={resource.url}>{resource.title}<span aria-hidden="true">→</span></Link>
              </li>
            ))}
          </ul>
        ) : <p>No resources are available.</p>}
      </section>
    </Shell>
  )
}
