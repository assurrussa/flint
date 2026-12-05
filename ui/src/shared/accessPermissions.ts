// The wire catalogue contains exact permission keys, not descriptions or an entity directory.
// Labels and groups are presentation only; never build a grant from a display label.
import type { Parameters } from './locale.ts'

type Translate = (text: string, values?: Parameters) => string
type Choice = { key: string; label: string }
export type PermissionGroup = { key: string; label: string; choices: Choice[] }
const title = (text: string) => text.charAt(0).toUpperCase() + text.slice(1)
const readable = (key: string) => title(key.replace(/[._-]+/g, ' ').trim()) || key

const actions = new Map([
  ['list', 'View list'], ['update', 'Edit'], ['create', 'Create'], ['delete', 'Delete'], ['manage', 'Manage'],
])

export function permissionGroups(keys: readonly string[], t: Translate): PermissionGroup[] {
  const groups = new Map<string, PermissionGroup>()
  for (const key of new Set(keys)) {
    const separator = key.lastIndexOf('.')
    const scoped = separator > 0 && separator < key.length - 1
    const area = scoped ? key.slice(0, separator) : ''
    const action = scoped ? key.slice(separator + 1) : key
    let group = groups.get(area)
    if (!group) {
      const resource = area.startsWith('resource.') ? area.slice('resource.'.length) : ''
      const label = resource ? t('Resource: {name}', { name: t(readable(resource)) }) :
        area ? t(readable(area)) : t('Other permissions')
      group = { key: area, label, choices: [] }
      groups.set(area, group)
    }
    group.choices.push({ key, label: t(actions.get(action) ?? readable(action)) })
  }
  return Array.from(groups.values())
}

export function visibleChoices(group: PermissionGroup, search: string) {
  const query = search.trim().toLocaleLowerCase()
  return !query || group.label.toLocaleLowerCase().includes(query) ? group.choices :
    group.choices.filter(({ key, label }) => (key + ' ' + label).toLocaleLowerCase().includes(query))
}

export function selectedChoices(keys: readonly string[], saved: readonly string[]) {
  const initial = new Set(saved)
  return new Set(keys.filter(key => initial.has(key)))
}

export function groupSelection(group: PermissionGroup, selected: ReadonlySet<string>) {
  const count = group.choices.filter(choice => selected.has(choice.key)).length
  return { count, state: count === 0 ? 'none' : count === group.choices.length ? 'all' : 'partial' } as const
}

export function withChoices(selected: ReadonlySet<string>, keys: Iterable<string>, checked: boolean) {
  const next = new Set(selected)
  for (const key of keys) checked ? next.add(key) : next.delete(key)
  return next
}
