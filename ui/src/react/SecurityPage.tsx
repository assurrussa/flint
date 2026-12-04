import { Link } from '@inertiajs/react'
import { useEffect } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/security.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { Shell } from './Shell.tsx'

export function SecurityPage({ accountHTML, ...props }: ShellProps & { accountHTML: string }) {
  const { t } = useLocale()
  const title = t('Account security')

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
      {/* Flint renders this fragment from its own escaped server template. */}
      <div className="flint-security-content" dangerouslySetInnerHTML={{ __html: accountHTML }} />
    </Shell>
  )
}
