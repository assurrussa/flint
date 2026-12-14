import type { ShellProps } from './contracts.ts'
import { currentLocale, localizedError, translate } from './locale.ts'
import { requestJSON } from './request.ts'

type Settings = NonNullable<ShellProps['workspace']>
type Entry = Settings['entries'][string]
// Keep in-flight edits scoped to the current page and account. Never mutate Inertia props.
const local = new WeakMap<Settings, Record<string, Entry>>()

function entry(settings: Settings, key: string) {
  return local.get(settings)?.[key] ?? settings.entries[key]
}

export function readWorkspace<T>(props: ShellProps, key: string): T | undefined {
  return props.workspace && entry(props.workspace, key)?.value as T | undefined
}

export function workspaceRevision(props: ShellProps, key: string) {
  return BigInt((props.workspace && entry(props.workspace, key)?.revision) ?? '0')
}

export async function saveWorkspace<T>(props: ShellProps, key: string, value: T): Promise<void> {
  const settings = props.workspace
  const message = (text: string) => translate(currentLocale.getState().language, text)
  if (!settings?.url) throw new Error(message('Could not save settings.'))
  const previous = entry(settings, key)
  if (JSON.stringify(previous?.value) === JSON.stringify(value)) return
  const { response, data } = await requestJSON<Entry & { code?: string }>(settings.url, 'POST',
    { key, value, revision: previous?.revision ?? '0' })
  if (response.status === 409) throw new Error(message('These settings changed elsewhere. Reload to review them.'))
  if (response.status === 422 && (data.code === 'workspace_too_large' || data.code === 'invalid_workspace')) {
    throw new Error(localizedError(currentLocale.getState().language, '', data.code))
  }
  if (!response.ok || !data.revision) throw new Error(message('Could not save settings.'))
  local.set(settings, { ...local.get(settings), [key]: { revision: data.revision, value: data.value } })
}
