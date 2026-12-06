import { panelURL } from '../shared/panelPath.ts'
import { Link } from '@inertiajs/react'

import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function DashboardPage({ appearanceSettingsUrl, resources = [], ...shell }: ShellProps & {
  appearanceSettingsUrl?: string
  resources?: NavigationLink[]
}) {
  const { language, t } = useLocale()
  return (
    <Shell {...shell} title={t('Dashboard')} active={panelURL()}>
      <header className="flint-heading">
        <h1>{t('Dashboard')}</h1>
        {appearanceSettingsUrl && <Link className="flint-button flint-button-secondary" href={appearanceSettingsUrl}>{t('Appearance settings')}</Link>}
      </header>
      <section className="flint-panel flint-section" aria-labelledby="resources-heading">
        <h2 id="resources-heading">{t('Resources')}</h2>
        {resources.length ? (
          <ul className="flint-dashboard-list">
            {resources.map(resource => (
              <li key={resource.url}>
                <Link href={resource.url}>{localized(language, resource.title, resource.titles)}<span aria-hidden="true">→</span></Link>
              </li>
            ))}
          </ul>
        ) : <p>{t('No resources are available.')}</p>}
      </section>
    </Shell>
  )
}
