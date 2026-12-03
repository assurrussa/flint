import { Link } from '@inertiajs/react'
import type { ComponentType } from 'react'
import registry from 'virtual:flint-slots'

import type { SettingComponentProps, ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { settingsNavigation, settingsSectionTitle } from '../shared/settings.ts'
import '../shared/settings.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

const slots = registry as Record<string, ComponentType<SettingComponentProps>>

export function SettingsPage(props: ShellProps) {
  const { language, t } = useLocale()
  const { settingsItems = [], settingsSection } = props
  const sectionItems = settingsItems.filter(item => item.group === settingsSection)
  const title = t('Settings')

  return (
    <Shell {...props} title={title}>
      <header className="flint-heading">
        <h1>{title}</h1>
        {props.profile && (
          <Link className="flint-button flint-button-secondary flint-settings-back" href={props.profile.profileUrl}>
            <Icon name="back" />{t('Back to profile')}
          </Link>
        )}
      </header>
      <div className="flint-settings">
        <nav className="flint-settings-nav" aria-label={title}>
          {settingsNavigation(settingsItems).map(group => (
            <div key={group.title} className="flint-settings-group">
              <p>{t(group.title)}</p>
              <ul>
                {group.links.map(link => (
                  <li key={link.id}>
                    {link.section
                      ? <Link href={link.url} preserveState preserveScroll
                              aria-current={link.section === settingsSection ? 'page' : undefined}>
                          {t(link.title)}
                        </Link>
                      : <a href={link.url}>{localized(language, link.title, link.titles)}</a>}
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
        {settingsSection && (
          <section className="flint-panel flint-section" aria-labelledby="flint-settings-section">
            <h2 id="flint-settings-section">{t(settingsSectionTitle(settingsSection))}</h2>
            <div className="flint-settings-controls">
              {sectionItems.map(item => {
                const Component = item.component && slots[item.component]
                return Component && <Component key={item.id} {...props} setting={item} data={props.slotProps?.[item.id]} />
              })}
            </div>
          </section>
        )}
      </div>
    </Shell>
  )
}
