import { Link } from '@inertiajs/react'
import { useEffect } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/security.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { SettingsNavigation } from './SettingsNavigation.tsx'
import { Shell } from './Shell.tsx'

export function SecurityPage({ accountHTML, accountSection, ...props }: ShellProps & { accountHTML: string, accountSection?: string }) {
  const { t } = useLocale()
  const title = t('Settings')

  useEffect(() => {
    if (window.location.hash === '#confirm-email') document.getElementById('confirm-email')?.scrollIntoView()
  }, [accountHTML])

  return (
    <Shell {...props} title={title}>
      <header className="flint-heading flint-security-header">
        <h1>{title}</h1>
        {props.profile && (
          <Link className="flint-button flint-button-secondary" href={props.profile.profileUrl}>
            <Icon name="back" />{t('Back to profile')}
          </Link>
        )}
      </header>
      <div className="flint-settings">
        <SettingsNavigation {...props} accountSection={accountSection} />
        <section className="flint-security-content">
          <h2>{t(accountSection === 'account' ? 'Account' : 'Security')}</h2>
          {/* The server escapes all values inside this Flint-owned fragment. */}
          <div dangerouslySetInnerHTML={{ __html: accountHTML }} />
        </section>
      </div>
    </Shell>
  )
}
