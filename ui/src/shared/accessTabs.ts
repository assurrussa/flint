export const accessTabs = [
  { id: 'roles', label: 'Roles' },
  { id: 'members', label: 'Members' },
  { id: 'assignments', label: 'Assignments' },
] as const

export type AccessTab = typeof accessTabs[number]['id']

export function accessSelection(location: Pick<Location, 'hash' | 'search'> | undefined = typeof window === 'undefined' ? undefined : window.location) {
  const tab = accessTabs.find(tab => '#tab-' + tab.id === location?.hash)?.id ?? 'roles'
  const ids = new URLSearchParams(location?.search).getAll('role')
  // An ambiguous or empty filter must never silently show all assignments.
  const role = tab === 'assignments' && ids.length ? (ids.length === 1 ? ids[0] : '') : undefined
  return { tab, role }
}

export function initialAccessTab(): AccessTab {
  return accessSelection().tab
}

function updateAccessURL(url: URL, tab: AccessTab, role?: string) {
  if (tab === 'assignments' && role !== undefined) url.searchParams.set('role', role)
  else url.searchParams.delete('role')
  url.hash = 'tab-' + tab
}

export function assignmentURL(path: string, role?: string) {
  const url = new URL(path, 'https://flint.invalid')
  updateAccessURL(url, 'assignments', role)
  return url.pathname + url.search + url.hash
}

export function rememberAccessTab(tab: AccessTab, role?: string) {
  const url = new URL(window.location.href)
  updateAccessURL(url, tab, role)
  window.history.replaceState(window.history.state, '', url)
  return accessSelection(url)
}

export function nextAccessTab(tab: AccessTab, key: string): AccessTab | undefined {
  const at = accessTabs.findIndex(item => item.id === tab)
  const last = accessTabs.length - 1
  switch (key) {
    case 'ArrowRight': return accessTabs[(at + 1) % accessTabs.length]!.id
    case 'ArrowLeft': return accessTabs[(at + last) % accessTabs.length]!.id
    case 'Home': return accessTabs[0].id
    case 'End': return accessTabs[last]!.id
  }
}
