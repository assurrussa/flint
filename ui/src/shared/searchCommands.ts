import type { Localized } from './contracts.ts'
import type { IconName } from './icons.ts'
import { localized, type Language } from './locale.ts'

export interface SearchCommand {
  id: string
  title: string
  titles?: Localized
  group?: string
  groups?: Localized
  keywords?: readonly string[]
  icon?: IconName
  onSelect: () => void
}

const registry = new Map<string, SearchCommand>()
const listeners = new Set<() => void>()
let version = 0

function emit() {
  version++
  for (const listener of listeners) listener()
}

/**
 * Registers custom client-side commands into the Cmd/Ctrl+K search palette.
 * Returns a cleanup function that unregisters the supplied commands.
 */
export function registerSearchCommands(commands: readonly SearchCommand[]): () => void {
  const added: Array<[string, SearchCommand]> = []
  for (const command of commands) {
    if (!command.id || typeof command.onSelect !== 'function') continue
    registry.set(command.id, command)
    added.push([command.id, command])
  }
  if (added.length) emit()
  return () => {
    let removed = false
    for (const [id, command] of added) {
      if (registry.get(id) === command && registry.delete(id)) removed = true
    }
    if (removed) emit()
  }
}

export function registeredSearchCommands(): SearchCommand[] {
  return [...registry.values()]
}

export function searchCommandsVersion(): number {
  return version
}

export function subscribeSearchCommands(listener: () => void): () => void {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export function filterSearchCommands(language: Language, query: string): SearchCommand[] {
  const term = query.trim().toLowerCase()
  const all = registeredSearchCommands()
  if (!term) return all
  return all.filter(command => {
    const title = localized(language, command.title, command.titles).toLowerCase()
    const group = command.group ? localized(language, command.group, command.groups).toLowerCase() : ''
    if (title.includes(term) || group.includes(term)) return true
    return command.keywords?.some(word => word.toLowerCase().includes(term)) ?? false
  })
}
