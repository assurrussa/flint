import { Link } from '@inertiajs/react'
import type { ComponentType } from 'react'
import registry from 'virtual:flint-slots'

import type { SettingComponentProps, ShellProps } from '../shared/contracts.ts'
import { settingsSectionTitle } from '../shared/settings.ts'
import '../shared/settings.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { BrandEditor } from './BrandEditor.tsx'
import { SettingsNavigation } from './SettingsNavigation.tsx'
import { Shell } from './Shell.tsx'

const slots = registry as Record<string, ComponentType<SettingComponentProps>>

export function SettingsPage(props: ShellProps) {
  const { t } = useLocale()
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
        <SettingsNavigation {...props} />
        {settingsSection && (
          <section className="flint-panel flint-section" aria-labelledby="flint-settings-section">
            <h2 id="flint-settings-section">{t(settingsSectionTitle(settingsSection))}</h2>
            <div className="flint-settings-controls">
              {sectionItems.map(item => {
                const Component = item.component && slots[item.component]
                return Component && <Component key={item.id} {...props} setting={item} data={props.slotProps?.[item.id]} />
              })}
            </div>
            {settingsSection === 'appearance' && <BrandEditor brand={props.brand} />}
          </section>
        )}
      </div>
    </Shell>
  )
}
