import { Link } from '@inertiajs/react'
import { useRef, useState } from 'react'
import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { activeSetting, settingsNavigation, type SettingsLink } from '../shared/settings.ts'
import '../shared/settings.css'
import { Icon } from './Icon.tsx'
import { useLocale } from './locale.ts'

export function SettingsNavigation({ settingsItems, profile, settingsSection, accountSection, activeSettingsUrl }: ShellProps & { accountSection?: string, activeSettingsUrl?: string }) {
  const { language, t } = useLocale()
  const groups = settingsNavigation(settingsItems ?? [], profile)
  const toggle = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  const active = (link: SettingsLink) => activeSetting(link, settingsSection, accountSection, activeSettingsUrl)
  const current = groups.flatMap(group => group.links).find(active)
  function close() {
    if (!open) return
    setOpen(false)
    toggle.current?.focus({ preventScroll: true })
  }
  if (!groups.length) return null
  return (
    <nav className="flint-settings-nav" aria-label={t('Settings')} data-open={open}
      onKeyDown={event => { if (event.key === 'Escape') close() }}
      onClick={event => { if (event.target instanceof Element && event.target.closest('a')) close() }}>
      <button ref={toggle} type="button" className="flint-button flint-button-secondary flint-settings-toggle"
        aria-expanded={open} onClick={() => setOpen(!open)}>
        <span className="flint-sr-only">{t('Settings sections')}</span>
        {current ? localized(language, t(current.title), current.titles) : t('Settings')}
        <Icon name="chevron" />
      </button>
      {groups.map(group => <div key={group.title} className="flint-settings-group">
        <p>{t(group.title)}</p>
        <ul>{group.links.map(link => <li key={link.id}>
          {link.section || link.inertia
            ? <Link href={link.url} preserveState={!!link.section} preserveScroll={!!link.section}
                aria-current={active(link) ? 'page' : undefined}>
                {localized(language, t(link.title), link.titles)}
              </Link>
            : <a href={link.url} aria-current={active(link) ? 'page' : undefined}>{localized(language, t(link.title), link.titles)}</a>}
        </li>)}</ul>
      </div>)}
    </nav>
  )
}
