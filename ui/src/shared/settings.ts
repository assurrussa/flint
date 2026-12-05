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
}

export function settingsNavigation(items: SettingItem[], profile?: Profile) {
  const personal: SettingsLink[] = []
  const project: SettingsLink[] = []

  if (items.some(item => item.group === 'interface')) {
    personal.push({ id: 'section:interface', ...sections.interface, section: 'interface' })
  }
  if (profile?.accountUrl) personal.push({ id: 'account', title: 'Account', url: profile.accountUrl })
  if (profile?.securityUrl) personal.push({ id: 'security', title: 'Security', url: profile.securityUrl })
  for (const { id, group, title, titles, url } of items) {
    if (group === 'security' && url && !personal.some(link => link.url === url)) personal.push({ id: 'link:' + id, title, titles, url })
  }
  if (items.some(item => item.group === 'appearance')) {
    project.push({ id: 'section:appearance', ...sections.appearance, section: 'appearance' })
  }

  return [
    { title: 'Personal settings', links: personal },
    { title: 'Project settings', links: project },
  ].filter(group => group.links.length > 0)
}
