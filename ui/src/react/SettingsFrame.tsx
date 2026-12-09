import { Link } from '@inertiajs/react'
import type { ReactNode } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/settings.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { SettingsNavigation } from './SettingsNavigation.tsx'
import { Shell } from './Shell.tsx'

export function SettingsFrame({
  title, activeSettingsUrl, accountSection, back, backLabel, children, ...props
}: ShellProps & {
  title: string
  activeSettingsUrl?: string
  accountSection?: string
  back?: string
  backLabel?: string
  children: ReactNode
}) {
  const { t } = useLocale()
  const returnURL = back || props.profile?.profileUrl

  return <Shell {...props} title={t(title)}>
    <header className="flint-heading flint-settings-heading">
      <h1>{t('Settings')}</h1>
      {returnURL && <Link className="flint-button flint-button-secondary flint-settings-back" href={returnURL}>
        <Icon name="back" />{t(backLabel || 'Back to profile')}
      </Link>}
    </header>
    <div className="flint-settings">
      <SettingsNavigation {...props} accountSection={accountSection} activeSettingsUrl={activeSettingsUrl} />
      <div className="flint-settings-content">
        <h2 id="flint-settings-section" className="flint-settings-section-title">{t(title)}</h2>
        {children}
      </div>
    </div>
  </Shell>
}
