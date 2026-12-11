import { panelURL } from './panelPath.ts'
import { appearanceURL } from './appearance.ts'
import type { Localized, Profile, SettingItem, SettingsSection } from './contracts.ts'

const sections = {
  interface: { title: 'Interface', url: panelURL('/settings/interface') },
  appearance: { title: 'Project appearance', url: appearanceURL },
} satisfies Record<SettingsSection, { title: string, url: string }>

export function settingsSectionTitle(section: SettingsSection) {
  return sections[section].title
}

interface SettingsLink {
  id: string
  title: string
  titles?: Localized
  url: string
  section?: SettingsSection
  inertia?: boolean
}

export function settingsNavigation(items: SettingItem[], profile?: Profile) {
  const personal: SettingsLink[] = []
  const project: SettingsLink[] = []

  const interfaceItem = items.find(item => item.group === 'interface')
  if (interfaceItem) {
    personal.push({ id: 'section:interface', ...sections.interface, url: interfaceItem.url || sections.interface.url, section: 'interface' })
  }
  if (profile?.accountUrl) personal.push({ id: 'account', title: 'Account', url: profile.accountUrl, inertia: true })
  if (profile?.securityUrl) personal.push({ id: 'security', title: 'Security', url: profile.securityUrl, inertia: true })
  const appearanceItem = items.find(item => item.group === 'appearance')
  if (appearanceItem) {
    project.push({ id: 'section:appearance', ...sections.appearance, url: appearanceItem.url || sections.appearance.url, section: 'appearance' })
  }
  for (const { id, group, title, titles, url, inertia, project: shared } of items) {
    if (group !== 'security' || !url || personal.some(link => link.url === url) || project.some(link => link.url === url)) continue
    const links = shared ? project : personal
    links.push({ id: 'link:' + id, title, titles, url, inertia })
  }

  return [
    { title: 'Personal settings', links: personal },
    { title: 'Project settings', links: project },
  ].filter(group => group.links.length > 0)
}
