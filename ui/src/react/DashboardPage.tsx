import { panelURL } from '../shared/panelPath.ts'
import { Link } from '@inertiajs/react'

import type { NavigationLink, ShellProps } from '../shared/contracts.ts'
import { sidebarLink } from '../shared/navigation.ts'
import { useLocale } from './locale.ts'
import { Icon } from './Icon.tsx'
import { DashboardWidgets } from './DashboardWidgets.tsx'
import { dashboardEmpty, dashboardKey, type Widget } from '../shared/dashboard.ts'
import { Shell } from './Shell.tsx'
import { SlotOutlet } from './SlotOutlet.tsx'

export function DashboardPage({ appearanceSettingsUrl, resources = [], dashboardWidgets = [], ...shell }: ShellProps & {
  appearanceSettingsUrl?: string
  resources?: NavigationLink[]
  dashboardWidgets?: Widget[]
}) {
  const { language, t } = useLocale()
  const links = resources.map(resource => sidebarLink(resource, language, shell.navigationBadges))
  return (
    <Shell {...shell} title={t('Dashboard')} active={panelURL()}>
      <div className="flint-dashboard-overview">
        <header className="flint-heading">
          <h1>{t('Dashboard')}</h1>
          {appearanceSettingsUrl && <Link className="flint-button flint-button-secondary" title={t('Appearance settings')}
            href={appearanceSettingsUrl}><Icon name="settings" /><span>{t('Appearance settings')}</span></Link>}
        </header>
        <SlotOutlet entries={shell.slots?.['dashboard.before']} props={shell} />
        {dashboardEmpty(shell, dashboardWidgets, resources) && <p>{t('No data yet.')}</p>}
        {!!dashboardWidgets.length && <DashboardWidgets key={dashboardKey(shell, dashboardWidgets)} widgets={dashboardWidgets} shell={shell} />}
      </div>
      {!!links.length && <section className="flint-panel flint-section flint-dashboard-resources" aria-labelledby="resources-heading">
        <h2 id="resources-heading">{t('Resources')}</h2>
        <ul className="flint-dashboard-list">
          {links.map(resource => (
            <li key={resource.url}>
              <Link href={resource.url} aria-description={resource.label || undefined} title={resource.help ? undefined : resource.tooltip} data-flint-tooltip={resource.help}>
                <Icon name={resource.icon} /><span>{resource.text}</span>
                {resource.label && <span className="flint-nav-badge" data-tone={resource.tone} aria-hidden="true">{resource.label}</span>}
                <Icon name="chevron" />
              </Link>
            </li>
          ))}
        </ul>
      </section>}
      <SlotOutlet entries={shell.slots?.['dashboard.after']} props={shell} />
    </Shell>
  )
}
