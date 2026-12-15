import type { ComponentType } from 'react'
import registry from 'virtual:flint-slots'

import type { SettingComponentProps, ShellProps } from '../shared/contracts.ts'
import { settingsSectionTitle } from '../shared/settings.ts'
import { BrandEditor } from './BrandEditor.tsx'
import { SettingsFrame } from './SettingsFrame.tsx'

const slots = registry as Record<string, ComponentType<SettingComponentProps<unknown>> | undefined>

export function SettingsPage(props: ShellProps) {
  const { settingsItems = [], settingsSection } = props
  const sectionItems = settingsItems.filter(item => item.group === settingsSection)

  return (
    <SettingsFrame {...props} title={settingsSection ? settingsSectionTitle(settingsSection) : 'Settings'}>
        {settingsSection && (
          <section className="flint-panel flint-section" aria-labelledby="flint-settings-section">
            <div className="flint-settings-controls">
              {sectionItems.map(item => {
                const Component = item.component && slots[item.component]
                return Component && <Component key={item.id} {...props} setting={item} data={props.slotProps?.[item.id]} />
              })}
            </div>
            {settingsSection === 'appearance' && <BrandEditor brand={props.brand} />}
          </section>
        )}
    </SettingsFrame>
  )
}
