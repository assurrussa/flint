import type { NavigationGroup, NavigationLink } from './contracts.ts'
import { panelURL } from './panelPath.ts'
import type { IconName } from './icons.ts'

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

export function sidebarClosed() {
  try {
    return localStorage.getItem(desktopNavigationKey) === 'true'
  } catch {
    return false
  }
}

export function saveSidebar(closed: boolean) {
  try {
    localStorage.setItem(desktopNavigationKey, String(closed))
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

export function manageDialog(dialog: HTMLDialogElement, trigger: HTMLElement) {
  function close() { trigger.focus() }
  dialog.addEventListener('close', close)
  return () => dialog.removeEventListener('close', close)
}

export function initials(name: string, email: string) {
  return (name.trim() || email).split(/\s+/).slice(0, 2).map(word => [...word][0]).join('').toUpperCase()
}

export function navigationIcon(url: string): IconName {
  if (url === panelURL('/')) return 'home'
  if (url === panelURL('/settings/profile') || url === panelURL('/access/administrators')) return 'profile'
  if (url === panelURL('/access')) return 'lock'
  return url === panelURL('/settings') || url.startsWith(panelURL('/settings/')) ? 'settings' : 'grid'
}

export function closeDisclosure(details: HTMLDetailsElement | null) {
  if (!details?.open) return
  details.open = false
  details.querySelector('summary')?.focus()
}

export function handleDisclosure(details: HTMLDetailsElement) {
  function outside(event: MouseEvent) {
    if (details.open && !event.composedPath().includes(details)) details.open = false
  }
  function focusOut(event: FocusEvent) {
    if (event.relatedTarget instanceof Node && !details.contains(event.relatedTarget)) details.open = false
  }
  function escape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || !details.open) return
    event.preventDefault()
    event.stopPropagation()
    closeDisclosure(details)
  }
  window.addEventListener('pointerdown', outside)
  details.addEventListener('focusout', focusOut)
  details.addEventListener('keydown', escape)
  return () => {
    window.removeEventListener('pointerdown', outside)
    details.removeEventListener('focusout', focusOut)
    details.removeEventListener('keydown', escape)
  }
}

export function groupedNavigation(links: NavigationLink[], headings: NavigationGroup[] = []) {
  const groups = new Map(headings.map(group => [group.id, { group, children: [] as NavigationLink[] }]))
  const parents = new Map(links.map(link => [link.id, link.parent]))
  const result: ({ link: NavigationLink } | { group: NavigationGroup, children: NavigationLink[] })[] = []
  for (const link of links) {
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
