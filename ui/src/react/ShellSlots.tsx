import { Link } from '@inertiajs/react'
import { useEffect, useRef, useSyncExternalStore } from 'react'
import { currentAppearance, modes, nextMode } from '../shared/appearance.ts'
import type { ShellProps, SlotProps } from '../shared/contracts.ts'
import { modeIcons } from '../shared/icons.ts'
import { currentLocale, localized } from '../shared/locale.ts'
import { handleDisclosure, initials } from '../shared/navigation.ts'
import { csrfToken } from '../shared/request.ts'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export { Search } from './Search.tsx'

export function LocaleControl({ localeUrl }: ShellProps) {
  const { language, saving, error, t } = useLocale()
  if (!localeUrl) return null
  return (
    <div className="flint-header-control">
      <label className="flint-locale">
        <Icon name="language" />
        <select aria-label={t('Language')} value={language} disabled={saving}
                onChange={event => void currentLocale.save(localeUrl, event.target.value === 'ru' ? 'ru' : 'en')}>
          <option value="en" lang="en">EN</option><option value="ru" lang="ru">RU</option>
        </select>
      </label>
      {error && <span className="flint-header-error" role="status">{t(error)}</span>}
    </div>
  )
}

export function ThemeControl({ themeUrl }: ShellProps) {
  const { mode, savingMode, modeError } = useSyncExternalStore(currentAppearance.subscribe, currentAppearance.getState)
  const { t } = useLocale()
  if (!themeUrl) return null
  const next = nextMode(mode)
  const label = t('{mode}. Switch to {next} mode', { mode: t(modes[mode]), next: t(modes[next]) })
  return (
    <div className="flint-header-control">
      <button className="flint-icon-button" title={label} aria-label={label} disabled={savingMode}
              onClick={() => void currentAppearance.setMode(next, themeUrl)} type="button">
        <Icon name={modeIcons[mode]} />
      </button>
      {modeError && <span className="flint-header-error" role="status">{t(modeError)}</span>}
    </div>
  )
}

export function Account({ profile }: ShellProps) {
  const { t } = useLocale()
  const details = useRef<HTMLDetailsElement>(null)
  useEffect(() => {
    if (details.current) return handleDisclosure(details.current)
  }, [!!profile])
  if (!profile) return null
  return (
    <details ref={details} className="flint-account">
      <summary aria-label={t('Profile')} title={t('Profile')}>
        <span className="flint-avatar" aria-hidden="true">
          {profile.avatarUrl ? <img src={profile.avatarUrl} alt="" /> : initials(profile.name, profile.email)}
        </span>
        <span className="flint-account-identity">
          <strong>{profile.name || profile.email}</strong>
          {profile.name && <span>{profile.email}</span>}
          {profile.role && <small>{profile.role}</small>}
        </span>
        <Icon name="down" />
      </summary>
      <div className="flint-account-menu">
        <Link href={profile.profileUrl} onClick={() => details.current?.removeAttribute('open')}><Icon name="profile" />{t('Profile')}</Link>
        {profile.settingsUrl && (
          <Link href={profile.settingsUrl} onClick={() => details.current?.removeAttribute('open')}><Icon name="settings" />{t('Settings')}</Link>
        )}
        {profile.logoutUrl && (
          <form action={profile.logoutUrl} method="post">
            <input name="_token" type="hidden" value={csrfToken()} />
            <button type="submit"><Icon name="logout" />{t('Sign out')}</button>
          </form>
        )}
      </div>
    </details>
  )
}

export function Sidebar({ navigation = [], homeUrl = '/', active, activeUrl, onNavigate }: SlotProps) {
  const { language, t } = useLocale()
  return (
    <nav className="flint-nav" aria-label={t('Administration')}>
      {navigation.map(link => (
        <Link key={link.id ?? link.url} href={link.url} onClick={event => onNavigate?.(event.nativeEvent)}
              aria-current={link.active || link.url === (activeUrl ?? active) ? 'page' : undefined}>
          <Icon name={link.url === '/admin' ? 'home' : link.url.startsWith('/admin/settings/') ? 'settings' : 'grid'} />
          <span>{localized(language, link.title, link.titles)}</span>
        </Link>
      ))}
      <a className="flint-home" href={homeUrl}>{t('Back to application')}</a>
    </nav>
  )
}

export function Breadcrumbs({ breadcrumbs }: ShellProps) {
  const { language, t } = useLocale()
  if (!breadcrumbs?.length) return null
  return (
    <nav className="flint-breadcrumbs" aria-label={t('Breadcrumbs')}>
      <ol>
        {breadcrumbs.map((crumb, index) => {
          const last = index === breadcrumbs.length - 1
          const title = localized(language, crumb.title, crumb.titles)
          return <li key={index}>
            {index > 0 && <Icon name="chevron" />}
            {crumb.url && !last ? <Link href={crumb.url}>{title}</Link>
              : <span aria-current={last ? 'page' : undefined}>{title}</span>}
          </li>
        })}
      </ol>
    </nav>
  )
}

export function Version({ flintVersion }: ShellProps) {
  const { t } = useLocale()
  return <div className="flint-version">Flint · {flintVersion || t('development build')}</div>
}
