export const accessTabs = [
  { id: 'roles', label: 'Roles' },
  { id: 'members', label: 'Members' },
  { id: 'assignments', label: 'Assignments' },
] as const

export type AccessTab = typeof accessTabs[number]['id']

export function initialAccessTab(): AccessTab {
  const key = typeof window === 'undefined' ? '' : window.location.hash.slice(1)
  return accessTabs.find(tab => 'tab-' + tab.id === key)?.id ?? 'roles'
}

export function rememberAccessTab(tab: AccessTab) {
  const url = new URL(window.location.href)
  url.hash = 'tab-' + tab
  window.history.replaceState(window.history.state, '', url)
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
