import { useEffect } from 'react'

import type { ShellProps } from '../shared/contracts.ts'
import '../shared/security.css'
import { SettingsFrame } from './SettingsFrame.tsx'

export function SecurityPage({ accountHTML, accountSection, ...props }: ShellProps & { accountHTML: string, accountSection?: string }) {
  useEffect(() => {
    if (window.location.hash === '#confirm-email') document.getElementById('confirm-email')?.scrollIntoView()
  }, [accountHTML])

  return (
    <SettingsFrame {...props} title={accountSection === 'account' ? 'Account' : 'Security'} accountSection={accountSection ?? 'security'}>
      <section className="flint-security-content" aria-labelledby="flint-settings-section">
          {/* The server escapes all values inside this Flint-owned fragment. */}
          <div dangerouslySetInnerHTML={{ __html: accountHTML }} />
      </section>
    </SettingsFrame>
  )
}
