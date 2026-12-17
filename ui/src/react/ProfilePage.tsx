import { Link } from '@inertiajs/react'
import { useLayoutEffect, useRef } from 'react'

import type { ProfilePageProps } from '../shared/contracts.ts'
import { initials } from '../shared/navigation.ts'
import { csrfToken } from '../shared/request.ts'
import { singleProfileRole } from '../shared/settings.ts'
import { guardAccountForm } from '../shared/settingsDraft.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'
import { ProfileForm } from './ProfileForm.tsx'
import { Shell } from './Shell.tsx'

export function ProfilePage({ profileForm, ...props }: ProfilePageProps) {
  const { t } = useLocale()
  const profile = props.profile
  const singleRole = singleProfileRole(profile)
  const contact = useRef<HTMLElement>(null)
  useLayoutEffect(() => guardAccountForm(contact.current?.querySelector('form') ?? null), [profile?.editUrl, profileForm?.url])
  return (
    <Shell {...props} title={t('Profile')} active={profile?.profileUrl}>
      <header className="flint-heading"><h1>{t('Profile')}</h1></header>
      {profile && (
        <div className="flint-profile">
          <section className="flint-panel flint-profile-header">
            <span className="flint-avatar flint-profile-avatar" aria-hidden="true">
              {profile.avatarUrl ? <img src={profile.avatarUrl} alt="" /> : initials(profile.name, profile.email)}
            </span>
            <div className="flint-profile-identity">
              <h2>{profile.name || profile.email}</h2>
              {singleRole && <ul className="flint-role-list"><li>{profile.role ? t(singleRole) : singleRole}</li></ul>}
            </div>
            {profile.settingsUrl && <Link className="flint-button flint-button-secondary" href={profile.settingsUrl}>
              <Icon name="settings" />{t('Settings')}
            </Link>}
          </section>
          <div className="flint-profile-cards">
            <section ref={contact} className="flint-panel flint-section">
              <h2>{t('Contact information')}</h2>
              {profile.name && profile.name !== profile.email && <dl><dt>{t('Email')}</dt><dd>{profile.email}</dd></dl>}
              {profileForm ? (
                <ProfileForm nativeForm={profileForm} />
              ) : profile.editUrl && <details className="flint-profile-edit">
                <summary>{t('Edit profile')}</summary>
                <form className="flint-account-form" action={profile.editUrl} method="post">
                  <input name="_token" type="hidden" value={csrfToken()} />
                  <label>{t('Display name')}<input name="name" required autoComplete="name" defaultValue={profile.name === profile.email ? '' : profile.name} /></label>
                  <button type="submit" className="flint-button">{t('Save name')}</button>
                </form>
              </details>}
            </section>
            {!singleRole && (profile.roles?.length || profile.role) ? <section className="flint-panel flint-section">
              <h2>{t('Account information')}</h2>
              <dl><dt>{t('Role')}</dt><dd>
                <ul className="flint-role-list">
                  {profile.role && <li>{t(profile.role)}</li>}
                  {profile.roles?.map(role => <li key={JSON.stringify(role)}>{role.name}{role.scope && <small>{role.scope}</small>}</li>)}
                </ul>
              </dd></dl>
            </section> : null}
          </div>
        </div>
      )}
    </Shell>
  )
}
