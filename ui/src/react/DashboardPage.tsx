import { panelURL } from '../shared/panelPath.ts'
import { Link } from '@inertiajs/react'

import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import { Icon } from './Icon.tsx'
import { DashboardWidgets } from './DashboardWidgets.tsx'
import { dashboardKey, type Widget } from '../shared/dashboard.ts'
import { Shell } from './Shell.tsx'
import { SlotOutlet } from './SlotOutlet.tsx'

export function DashboardPage({ appearanceSettingsUrl, resources = [], dashboardWidgets = [], ...shell }: ShellProps & {
  appearanceSettingsUrl?: string
  resources?: NavigationLink[]
  dashboardWidgets?: Widget[]
}) {
  const { language, t } = useLocale()
  return (
    <Shell {...shell} title={t('Dashboard')} active={panelURL()}>
      <div className="flint-dashboard-overview">
        <header className="flint-heading">
          <h1>{t('Dashboard')}</h1>
          {appearanceSettingsUrl && <Link className="flint-button flint-button-secondary" href={appearanceSettingsUrl}><Icon name="settings" /><span>{t('Appearance settings')}</span></Link>}
        </header>
        <SlotOutlet entries={shell.slots?.['dashboard.before']} props={shell} />
        {!!dashboardWidgets.length && <DashboardWidgets key={dashboardKey(shell, dashboardWidgets)} widgets={dashboardWidgets} shell={shell} />}
      </div>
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
      <SlotOutlet entries={shell.slots?.['dashboard.after']} props={shell} />
    </Shell>
  )
}
