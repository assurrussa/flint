import type { Localized, NavigationLink, ShellProps } from './contracts.ts'
import { notify } from './feedback.ts'
import { localized, translate, type Language, type Parameters } from './locale.ts'
import { refreshNavigationBadges } from './navigationBadges.ts'
import { filterLinks } from './search.ts'
import { filterSearchCommands } from './searchCommands.ts'
import { readWorkspace, saveWorkspace } from './workspace.ts'

interface NavigationSettings {
  favoriteIDs?: string[]
  recent?: Array<{ resource: string, id: string }>
}
export interface RecordResult extends NavigationLink {
  group: string
  groups?: Localized
}

export interface RecordSearch {
  records: RecordResult[]
  status: 'idle' | 'loading' | 'ready' | 'failed'
}

export function searchMessage(status: RecordSearch['status'], count: number) {
  if (status === 'failed') return 'Record search unavailable.'
  if (count) return
  if (status === 'loading') return 'Searching records…'
  return status === 'ready' ? 'No matching pages or records.' : 'No matching pages.'
}

const listeners = new Set<(id: string) => void>()
const updates = new WeakMap<object, Promise<void>>()

export function watchFavorites(nav: HTMLElement, refresh: (restore?: () => void) => void) {
  function changed(id: string) {
    const selector = 'button[data-flint-pin="' + CSS.escape(id) + '"]'
    // Check focus when the write completes, before either menu moves the row.
    const pin = nav.querySelector(selector)
    if (!pin || pin !== document.activeElement) return refresh()
    refresh(() => {
      if (!nav.isConnected || document.activeElement !== document.body) return
      const next = nav.querySelector<HTMLButtonElement>(selector)
      const folded = next?.closest('[inert]')
      if (folded) folded.parentElement?.querySelector<HTMLButtonElement>('.flint-nav-group-label')?.focus()
      else next?.focus()
    })
  }
  listeners.add(changed)
  return () => { listeners.delete(changed) }
}

export function favorites(props: ShellProps) {
  return readWorkspace<NavigationSettings>(props, 'navigation')?.favoriteIDs ?? []
}

function update(props: ShellProps, apply: (current: NavigationSettings) => NavigationSettings, favoriteID?: string) {
  const scope = props.workspace
  if (!scope?.url) return
  const previous = updates.get(scope) ?? Promise.resolve()
  const next = previous.then(async () => {
    const settings = readWorkspace<NavigationSettings>(props, 'navigation') ?? {}
    const changed = apply(settings)
    if (changed === settings) return
    await saveWorkspace(props, 'navigation', changed)
    if (favoriteID) listeners.forEach(listener => listener(favoriteID))
  }).catch((error: Error) => {
    if (favoriteID) notify({ type: 'error', message: error.message })
  })
  updates.set(scope, next)
  return next
}

export function toggleFavorite(props: ShellProps, id: string) {
  return update(props, current => {
    const ids = current.favoriteIDs ?? []
    return { ...current, favoriteIDs: ids.includes(id) ? ids.filter(key => key !== id) : [...ids, id] }
  }, id)
}

export function rememberRecord(props: ShellProps, resource: string, id: string) {
  if (!props.recordNavigation?.resources?.includes(resource) || !id) return
  return update(props, current => {
    const recent = current.recent ?? []
    if (recent[0]?.resource === resource && recent[0].id === id) return current
    const rest = recent.filter(item => item.resource !== resource || item.id !== id)
    return { ...current, recent: [{ resource, id }, ...rest].slice(0, 15) }
  })
}

export function recordResults(props: ShellProps, input: string, receive: (records: RecordResult[], error?: boolean) => void) {
  const endpoint = props.recordNavigation?.url
  const term = input.trim()
  if (!endpoint || (!term && !readWorkspace<NavigationSettings>(props, 'navigation')?.recent?.length)) return
  const controller = new AbortController()
  const timer = window.setTimeout(async () => {
    try {
      const url = new URL(endpoint, window.location.href)
      if (term) url.searchParams.set('q', term)
      const response = await fetch(url, { headers: { Accept: 'application/json' }, signal: controller.signal, credentials: 'same-origin' })
      if (!response.ok || response.redirected) throw new Error()
      const result = await response.json() as { items: RecordResult[] }
      if (!controller.signal.aborted) receive(result.items)
    } catch {
      if (!controller.signal.aborted) receive([], true)
    }
  }, term ? 200 : 0)
  return () => { window.clearTimeout(timer); controller.abort() }
}

export interface SearchPaletteOption extends NavigationLink {
  heading: string
  detail: string
  grouped: boolean
  onSelect?: () => void
}

export function searchOptions(props: ShellProps, language: Language, query: string, records: RecordResult[]): SearchPaletteOption[] {
  const grouped = !!query.trim()
  const pages: SearchPaletteOption[] = filterLinks(props.searchItems ?? [], language, query).map(item => ({
    ...item, heading: '', detail: item.url, grouped: false,
  }))
  const filteredCommands = filterSearchCommands(language, query)
  let previousCommandGroup = ''
  const commands: SearchPaletteOption[] = filteredCommands.map((cmd, index) => {
    const group = cmd.group ? localized(language, cmd.group, cmd.groups) : translate(language, 'Commands')
    const showHeading = index === 0 || group !== previousCommandGroup
    previousCommandGroup = group
    return {
      id: 'command:' + cmd.id,
      url: '#command:' + cmd.id,
      icon: cmd.icon,
      title: localized(language, cmd.title, cmd.titles),
      heading: showHeading ? group : '',
      detail: group,
      grouped: true,
      onSelect: cmd.onSelect,
    }
  })
  const results: SearchPaletteOption[] = records.map((item, index) => {
    const group = localized(language, item.group, item.groups)
    const heading = grouped ? group : translate(language, 'Recent records')
    const first = !index || (grouped && item.group !== records[index - 1].group)
    return { ...item, heading: first ? heading : '', detail: group, grouped }
  })
  return grouped ? [...commands, ...pages, ...results] : [...commands, ...results, ...pages]
}

export function selectedResultIndex(items: readonly NavigationLink[], url?: string) {
  return url ? Math.max(0, items.findIndex(item => item.url === url)) : 0
}

// Hosts can dispatch this event from an existing WebSocket subscription. Only
// the server-generated badge props are consumed, never event payloads.
export function badgeTriggers(seconds: number) {
  let pending = false
  function refresh() {
    if (document.hidden) { pending = true; return }
    pending = false
    refreshNavigationBadges()
  }
  function visible() { if (!document.hidden && pending) refresh() }
  const timer = seconds >= 5 ? window.setInterval(refresh, seconds * 1000) : undefined
  document.addEventListener('visibilitychange', visible)
  window.addEventListener('flint:refresh-badges', refresh)
  return () => {
    window.clearInterval(timer)
    document.removeEventListener('visibilitychange', visible)
    window.removeEventListener('flint:refresh-badges', refresh)
  }
}

export function workspaceShortcut(event: KeyboardEvent, help: () => void) {
  if (event.defaultPrevented || event.repeat || event.isComposing) return
  const path = event.composedPath()
  const editing = path.some(element => element instanceof HTMLElement &&
    (element.isContentEditable || element.matches('[role="textbox"]:not(input), textarea')))
  const modalSelector = 'dialog[open], [aria-modal="true"]:not([hidden])'
  const dialog = document.querySelector(modalSelector)
  const modified = event.metaKey || event.ctrlKey
  if (!editing && modified && !event.altKey && !event.shiftKey && event.key.toLowerCase() === 's') {
    const owner = path.find((target): target is HTMLElement => target instanceof HTMLElement && target.matches(modalSelector))
    if (dialog) {
      event.preventDefault()
      if (!owner || owner !== document.activeElement?.closest(modalSelector)) return
    }
    const save = (owner ?? document).querySelector<HTMLButtonElement>('[data-flint-save]')
    if (save && save.closest('dialog, [aria-modal="true"]') === (owner ?? null)) {
      event.preventDefault()
      save.click()
    }
    return
  }
  if (editing || dialog || modified || event.target instanceof HTMLInputElement || event.target instanceof HTMLSelectElement) return
  if (event.key === '?' && !event.altKey) { event.preventDefault(); help() }
  if (event.altKey && event.code === 'KeyN') {
    const create = document.querySelector<HTMLElement>('[data-flint-create]')
    if (create) { event.preventDefault(); create.click() }
  }
}

export function shortcutHelp(t: (key: string, params?: Parameters) => string) {
  return [['Ctrl/⌘ K', t('Search administration')], ['Alt N', t('New record')], ['Ctrl/⌘ S', t('Save')], ['Esc', t('Close')], ['?', t('Keyboard shortcuts')]]
}

export function paletteLifecycle(props: ShellProps, menu: HTMLDialogElement, input: HTMLInputElement,
  receive: (state: RecordSearch) => void) {
  const badges = props.recordNavigation && props.navigationBadges ? badgeTriggers(props.recordNavigation.badgeSeconds) : undefined
  const results = menu.querySelector('[role="listbox"]')
  let cancel: (() => void) | undefined
  function reset() {
    if (menu.open) return
    cancel?.()
    receive({ records: [], status: 'idle' })
  }
  function search() {
    cancel?.()
    // Touch scrolling can leave the selected index at zero, even after reopening.
    if (results) results.scrollTop = 0
    cancel = recordResults(props, input.value, (records, failed) => {
      receive({ records, status: failed ? 'failed' : 'ready' })
    })
    receive({ records: [], status: cancel ? 'loading' : 'idle' })
  }
  input.addEventListener('input', search)
  menu.addEventListener('close', reset)
  menu.addEventListener('flint:open', search)
  if (menu.open) search()
  return () => {
    cancel?.()
    badges?.()
    input.removeEventListener('input', search)
    menu.removeEventListener('close', reset)
    menu.removeEventListener('flint:open', search)
  }
}
