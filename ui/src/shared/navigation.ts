import { observeTooltips } from '../datagrid/tooltips.ts'
import type { NavigationGroup, NavigationLink, Profile, ShellProps } from './contracts.ts'
import { hostLabel, localized, localizedTitle, translate, type Language } from './locale.ts'
import { panelURL } from './panelPath.ts'
import { iconName, type IconName } from './icons.ts'

export { closeDisclosure, handleDisclosure } from './disclosure.ts'

let restoreOnNextPage = false

export function closeNavigation(dialog: HTMLDialogElement | null, nextPage = false) {
  if (!dialog?.open) return
  restoreOnNextPage = nextPage
  dialog.close()
}

export function manageNavigation(dialog: HTMLDialogElement, trigger: HTMLButtonElement) {
  const desktop = window.matchMedia(desktopQuery)
  const focusTrigger = () => {
    if (!desktop.matches) trigger.focus()
  }
  const closeOnDesktop = () => {
    if (desktop.matches) closeNavigation(dialog)
  }
  if (restoreOnNextPage) {
    restoreOnNextPage = false
    focusTrigger()
  }
  dialog.addEventListener('close', focusTrigger)
  desktop.addEventListener('change', closeOnDesktop)
  return () => {
    dialog.removeEventListener('close', focusTrigger)
    desktop.removeEventListener('change', closeOnDesktop)
  }
}

const desktopNavigationKey = 'flint.sidebar.closed'
export const desktopQuery = '(min-width: 47.001rem)'

const tabletQuery = '(max-width: 64rem)'

export function sidebarStorageKey(workspace: ShellProps['workspace']) {
  return workspace?.scope ? desktopNavigationKey + ':' + JSON.stringify([workspace.url, workspace.scope]) : desktopNavigationKey
}

export function observeShell(header: HTMLElement, setNarrow: (narrow: boolean) => void, updateSidebar: (value: boolean) => void, key: string) {
  const observer = new ResizeObserver(([entry]) => setNarrow(entry.contentRect.width < 640))
  const removeTips = observeTooltips(header.ownerDocument)
  observer.observe(header)
  const tablet = window.matchMedia(tabletQuery)
  const update = () => updateSidebar(sidebarClosed(key))
  update()
  tablet.addEventListener('change', update)
  return () => {
    removeTips()
    observer.disconnect()
    tablet.removeEventListener('change', update)
  }
}

const compactActions = new Set(['flint.operations', 'flint.inbox', 'flint.profile'])

// Keep Tab order in sync with the layout. Stable keys preserve the search
// dialog and notification controller when quick links move on resize.
export function headerGroups(header: NonNullable<ShellProps['slots']>[string] = [], narrow = false) {
  const search = { key: 'search', entries: [] as typeof header }
  const actions = { key: 'actions', entries: [] as typeof header }
  const links = { key: 'links', entries: [] as typeof header }
  for (const entry of header) {
    if (entry.id === 'flint.search') search.entries.push(entry)
    else if (!narrow || compactActions.has(entry.id)) actions.entries.push(entry)
    else links.entries.push(entry)
  }
  return narrow ? [search, actions, links] : [search, links, actions]
}

export function sidebarClosed(key: string) {
  try {
    // Retain the previous browser default until this workspace makes a choice.
    const saved = localStorage.getItem(key) ?? localStorage.getItem(desktopNavigationKey)
    if (saved !== null) return saved === 'true'
  } catch {
    // Storage can be blocked even when responsive layout is available.
  }
  return window.matchMedia(tabletQuery).matches
}

export function saveSidebar(closed: boolean, key: string) {
  try {
    localStorage.setItem(key, String(closed))
  } catch {
    // The drawer remains usable when local storage is unavailable.
  }
}

export function searchShortcut(event: KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey || event.defaultPrevented ||
      event.repeat || event.isComposing || event.key.toLowerCase() !== 'k') return false
  if (document.querySelector('dialog[open], [aria-modal="true"]:not([hidden])')) return false
  return !event.composedPath().some(target => target instanceof HTMLElement &&
    (target.isContentEditable || target.matches('input, textarea, select, [role="textbox"]')))
}

export function backdropClick(event: MouseEvent) {
  return event.target === event.currentTarget
}

export function keyboardModifiesClick(event: MouseEvent) {
  return event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0
}

// A held Enter must not activate the control that just received focus.
export function preventRepeatedEnter(event: Pick<KeyboardEvent, 'repeat' | 'key' | 'preventDefault'>) {
  if (event.repeat && event.key === 'Enter') event.preventDefault()
}

export function localizedHeaderLinks(links: ShellProps['headerLinks'], language: Language) {
  return (links ?? []).map(({ id, label, labels, icon, count, url, tooltip }) => ({
    ...(tooltip && { tooltip: translate(language, tooltip) }),
    id, url, label: hostLabel(language, label, labels),
    icon: iconName(icon),
    count: count && count > 0 ? count : undefined,
  }))
}

export function manageDialog(dialog: HTMLDialogElement, trigger: HTMLElement) {
  function close() {
    if (dialog.returnValue === 'command') {
      dialog.returnValue = ''
      return
    }
    trigger.focus()
  }
  dialog.addEventListener('close', close)
  return () => dialog.removeEventListener('close', close)
}

export function initials(name: string, email: string) {
  return (name.trim() || email).split(/\s+/).slice(0, 2).map(word => [...word][0]).join('').toUpperCase()
}

// Keep the control identifiable by both its short avatar and its full account name.
export function accountLabel(profile: Profile, label: string) {
  const avatar = profile.avatarUrl ? '' : initials(profile.name, profile.email)
  return [label, avatar, profile.name || profile.email, profile.role].filter(Boolean).join(' ')
}

export function navigationIcon(url: string, preferred?: string, declared?: string): IconName {
  const icon = iconName(preferred) ?? iconName(declared)
  if (icon) return icon
  if (url === panelURL('/')) return 'home'
  if (url === panelURL('/settings/profile') || url === panelURL('/access/administrators')) return 'profile'
  if (url === panelURL('/access')) return 'lock'
  if (url === panelURL('/workflows')) return 'workflow'
  if (url === panelURL('/queues')) return 'queue'
  return url === panelURL('/settings') || url.startsWith(panelURL('/settings/')) ? 'settings' : 'grid'
}

export function sidebarLink(link: NavigationLink, language: Language, badges: ShellProps['navigationBadges']) {
  const badge = link.id && badges && Object.hasOwn(badges, link.id) ? badges[link.id] : undefined
  const text = localizedTitle(language, link)
  const label = badge?.count && badge.count > 0
    ? String(badge.count) : localized(language, badge?.text ?? '', badge?.texts)
  const message = badge?.tooltip || link.tooltip
  const help = message && translate(language, message)
  return { ...link, text, label, tone: badge?.tone, ...(help && { help }), tooltip: help || (label ? `${text} (${label})` : text),
    icon: navigationIcon(link.url, badge?.icon, link.icon) }
}

export type SidebarLink = ReturnType<typeof sidebarLink>

export function groupedNavigation({ navigation = [], navigationGroups = [], navigationBadges }: ShellProps, language: Language, pinned: string[] = []) {
  const links = navigation.map(link => sidebarLink(link, language, navigationBadges))
  const groups = new Map(navigationGroups.map(group => [group.id, { group, children: [] as SidebarLink[] }]))
  const parents = new Map(links.map(link => [link.id, link.parent]))
  const result: ({ link: SidebarLink } | { group: NavigationGroup, children: SidebarLink[] })[] = []
  const favorites = pinned.flatMap(id => links.find(item => item.id === id) ?? [])
  if (favorites.length) result.push({
    // Keep the synthetic group outside the set of valid host navigation IDs.
    group: { id: ':favorites', title: 'Favorites', titles: { ru: 'Избранное' } }, children: favorites,
  })
  for (const link of links) {
    if (link.id && pinned.includes(link.id)) continue
    // Keep the full breadcrumb ancestry while placing child pages under
    // their parent's sidebar heading. Only authorized links are available.
    const section = groups.get(link.parent ?? '') ?? groups.get(parents.get(link.parent) ?? '')
    if (!section) {
      result.push({ link })
      continue
    }
    if (!section.children.length) result.push(section)
    section.children.push(link)
  }
  return result
}
