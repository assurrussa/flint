import { Link } from '@inertiajs/react'
import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { settingsNavigation } from '../shared/settings.ts'
import '../shared/settings.css'
import { useLocale } from './locale.ts'

export function SettingsNavigation({ settingsItems, profile, settingsSection, accountSection, activeSettingsUrl }: ShellProps & { accountSection?: string, activeSettingsUrl?: string }) {
  const { language, t } = useLocale()
  const groups = settingsNavigation(settingsItems ?? [], profile)
  if (!groups.length) return null
  return (
    <nav className="flint-settings-nav" aria-label={t('Settings')}>
      {groups.map(group => <div key={group.title} className="flint-settings-group">
        <p>{t(group.title)}</p>
        <ul>{group.links.map(link => <li key={link.id}>
          {link.section || link.inertia
            ? <Link href={link.url} preserveState={!!link.section} preserveScroll={!!link.section}
                aria-current={(link.section ? link.section === settingsSection : (link.id === accountSection || link.url === activeSettingsUrl)) ? 'page' : undefined}>
                {localized(language, t(link.title), link.titles)}
              </Link>
            : <a href={link.url} aria-current={(link.id === accountSection || link.url === activeSettingsUrl) ? 'page' : undefined}>{localized(language, t(link.title), link.titles)}</a>}
        </li>)}</ul>
      </div>)}
    </nav>
  )
}
