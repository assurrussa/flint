import { installRolePreview, rolePreviewLabel } from '../shared/rolePreview.ts'
import { Link } from '@inertiajs/react'
import { useEffect, useId, useLayoutEffect, useRef, useSyncExternalStore, useState } from 'react'
import { currentAppearance, modes, nextMode } from '../shared/appearance.ts'
import type { ShellProps, SlotProps } from '../shared/contracts.ts'
import { modeIcons } from '../shared/icons.ts'
import { currentLocale, localizedTitle, translate } from '../shared/locale.ts'
import { accountLabel, closeDisclosure, groupedNavigation, handleDisclosure, initials, preventRepeatedEnter, type SidebarLink } from '../shared/navigation.ts'
import { operationSummary, watchOperationCenter, type OperationCenter } from '../shared/operations.ts'
import '../shared/operations.css'
import { favorites, toggleFavorite, watchFavorites } from '../shared/recordNavigation.ts'
import '../shared/navigation.css'
import { csrfToken } from '../shared/request.ts'
import { Icon } from './Icon.tsx'
import { NotificationBell } from './NotificationBell.tsx'
import { useLocale } from './locale.ts'

export { Search } from './Search.tsx'

export function OperationIndicator({ operationCenter, operationsSummary }: SlotProps) {
  const center = operationCenter ?? operationsSummary
  const { t, language } = useLocale()
  const [current, setCurrent] = useState<OperationCenter | undefined>(center)
  useLayoutEffect(() => {
    if (!operationCenter || operationsSummary) {
      setCurrent(operationCenter ?? operationsSummary)
      return
    }
    setCurrent(operationCenter)
    return watchOperationCenter(operationCenter, setCurrent)
  }, [operationCenter, !!operationsSummary])
  const state = operationsSummary ?? current
  if (!state) return null
  const hint = operationSummary(state, language)
  return <Link href={state.url} className="flint-icon-button flint-operations-link"
    aria-label={t('My operations')} aria-description={hint} title={hint}>
    <Icon name="queue" /><span className="flint-operations-label">{t('My operations')}</span>
    {!!state.unread && <strong>{state.unread}</strong>}
    {!state.unread && !!state.active && <span className="flint-operations-active" />}
  </Link>
}

export function NotificationBellSlot({ notificationCenter }: SlotProps) {
  if (!notificationCenter) return null
  return <NotificationBell center={notificationCenter} />
}

export function LocaleControl({ localeUrl, locales }: ShellProps) {
  const { language, saving, error, locales: activeLocales, t } = useLocale()
  const details = useRef<HTMLDetailsElement>(null)
  useEffect(() => {
    if (details.current) return handleDisclosure(details.current)
  }, [localeUrl])
  if (!localeUrl) return null
  const options = locales?.length ? locales : activeLocales
  const current = options.find(option => option.code === language)
  return (
    <div className="flint-header-control">
      <details ref={details} className="flint-locale" aria-busy={saving}>
        <summary title={t('Language')}>
          <Icon name="language" /><span className="flint-sr-only">{t('Language')} </span><span>{current?.shortLabel ?? language.toUpperCase()}</span>
        </summary>
        <div className="flint-header-menu flint-locale-menu">
          {options.map(option => (
            <button key={option.code} type="button" lang={option.code} disabled={saving} aria-pressed={language === option.code}
                    onClick={() => {
                      closeDisclosure(details.current)
                      void currentLocale.save(localeUrl, option.code)
                    }}>
              {option.label}{language === option.code && <Icon name="check" />}
            </button>
          ))}
        </div>
      </details>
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
        <Icon name={modeIcons[mode]} /><span className="flint-theme-label">{t(modes[mode])}</span>
      </button>
      {modeError && <span className="flint-header-error" role="status">{t(modeError)}</span>}
    </div>
  )
}

export function Account({ profile, rolePreviewUrl }: ShellProps) {
  const { t, language } = useLocale()
  const details = useRef<HTMLDetailsElement>(null)
  const preview = useRef<HTMLDivElement>(null)
  const picker = useRef<ReturnType<typeof installRolePreview> | null>(null)
  useEffect(() => {
    if (details.current) return handleDisclosure(details.current)
  }, [!!profile])
  useEffect(() => {
    if (!preview.current || !rolePreviewUrl) return
    const installed = installRolePreview(preview.current, rolePreviewUrl, message => translate(language, message), language)
    picker.current = installed
    return () => {
      picker.current = null
      installed.dispose()
    }
  }, [!!profile, rolePreviewUrl, language])
  if (!profile) return null
  const name = profile.name || profile.email
  return (
    <>
      <details ref={details} className="flint-account">
        <summary aria-label={accountLabel(profile, t('Profile'))} title={name}>
          <span className="flint-avatar" aria-hidden="true">
            {profile.avatarUrl ? <img src={profile.avatarUrl} alt="" /> : initials(profile.name, profile.email) + ' '}
          </span>
          <span className="flint-account-identity">
            <strong>{name} </strong>
            {profile.role && <small>{profile.role}</small>}
          </span>
          <Icon name="down" />
        </summary>
        <div className="flint-header-menu flint-account-menu">
          <div className="flint-account-menu-name">
            <strong>{name}</strong>
            {name !== profile.email && <span>{profile.email}</span>}
            {profile.role && <small>{profile.role}</small>}
          </div>
          <Link href={profile.profileUrl} onClick={() => closeDisclosure(details.current)}><Icon name="profile" />{t('Profile')}</Link>
          {profile.settingsUrl && (
            <Link href={profile.settingsUrl} onClick={() => closeDisclosure(details.current)}><Icon name="settings" />{t('Settings')}</Link>
          )}
          {profile.securityUrl && (
            <a href={profile.securityUrl}><Icon name="lock" />{t('Security')}</a>
          )}
          {rolePreviewUrl && <button type="button" onClick={event => {
            const focusTarget = details.current?.querySelector('summary') ?? event.currentTarget
            closeDisclosure(details.current)
            void picker.current?.open(focusTarget)
          }}><Icon name="eye" />{rolePreviewLabel(language)}</button>}
          {profile.logoutUrl && (
            <form action={profile.logoutUrl} method="post" data-flint-exit>
              <input name="_token" type="hidden" value={csrfToken()} />
              <button type="submit"><Icon name="logout" />{t('Sign out')}</button>
            </form>
          )}
        </div>
      </details>
      {rolePreviewUrl && <div className="flint-role-mount" ref={preview} />}
    </>
  )
}

export function Sidebar(props: SlotProps) {
  const { homeUrl = '/', active, activeUrl, onNavigate, sidebarCollapsed } = props
  const { language, t } = useLocale()
  const groupPrefix = useId()
  const [folded, setFolded] = useState<string[]>([])
  const nav = useRef<HTMLElement>(null)
  const [change, update] = useState<{ restore?: () => void }>({})
  useLayoutEffect(() => watchFavorites(nav.current!, restore => update({ restore })), [])
  useLayoutEffect(() => change.restore?.(), [change])
  const pinned = favorites(props)
  const navLink = (link: SidebarLink) => {
    const selected = !!link.id && pinned.includes(link.id)
    const pin = t(selected ? 'Unpin {label}' : 'Pin {label}', { label: link.text })
    return <div className="flint-nav-entry" key={link.id ?? link.url}><Link href={link.url} onClick={event => onNavigate?.(event.nativeEvent)}
      title={link.help ? undefined : link.tooltip} data-flint-tooltip={link.help} aria-description={link.label || undefined}
      aria-current={link.active || link.url === (activeUrl ?? active) ? 'page' : undefined}>
      <Icon name={link.icon} />
      <span className="flint-nav-label">{link.text}</span>
      {link.label && <span aria-hidden="true" className="flint-nav-badge" data-tone={link.tone}>{link.label}</span>}
    </Link>
      {props.workspace?.url && link.id && !sidebarCollapsed && <button className="flint-pin" type="button" data-flint-pin={link.id}
        title={pin} aria-label={pin} aria-pressed={selected} onClick={() => void toggleFavorite(props, link.id!)}>
        <Icon name="star" />
      </button>}
    </div>
  }
  return (
    <nav ref={nav} className="flint-nav" aria-label={t('Administration')} onKeyDown={preventRepeatedEnter}>
      {groupedNavigation(props, language, pinned).map((item, index) => {
        if ('link' in item) return navLink(item.link)
        const { id } = item.group
        const label = localizedTitle(language, item.group)
        const controls = groupPrefix + '-' + index
        // The compact rail always exposes every destination, including folded groups.
        const hidden = !sidebarCollapsed && folded.includes(id)
        return <div className="flint-nav-group" key={id} role="group" aria-label={label}>
          {!sidebarCollapsed && <button type="button" className="flint-nav-group-label"
            data-flint-tooltip={item.group.tooltip && t(item.group.tooltip)} aria-expanded={!hidden}
            aria-controls={controls} onClick={() => setFolded(ids => ids.includes(id)
              ? ids.filter(key => key !== id) : [...ids, id])}>
            <span>{label}</span><Icon name="down" />
          </button>}
          <div className="flint-nav-items" id={controls} inert={hidden}>{item.children.map(navLink)}</div>
        </div>
      })}
      {homeUrl && <div className="flint-home-section">
        <a className="flint-home" href={homeUrl} data-flint-exit title={sidebarCollapsed ? t('Back to application') : undefined}>
          <Icon name="back" /><span className="flint-nav-label">{t('Back to application')}</span>
        </a>
      </div>}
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
          const title = localizedTitle(language, crumb)
          return <li key={index}>
            {index > 0 && <Icon name="chevron" />}
            {crumb.url && !last ? <Link href={crumb.url} onSuccess={crumb.onSuccess}>{title}</Link>
              : <span aria-current={last ? 'page' : undefined}>{title}</span>}
          </li>
        })}
      </ol>
    </nav>
  )
}

export function Version({ flintVersion, flintDevelopment }: ShellProps) {
  const { t } = useLocale()
  return (
    <div className="flint-version">
      <span>{`Flint · ${flintVersion || t('development build')}`}</span>
      {!flintVersion && flintDevelopment?.revision && <div className="flint-version-source">
        {flintDevelopment.branch && <bdi>{flintDevelopment.branch}</bdi>}
        <code>{flintDevelopment.revision}</code>
        {flintDevelopment.modified && <span>{t('uncommitted changes')}</span>}
      </div>}
    </div>
  )
}
