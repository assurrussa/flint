import type { ShellProps } from './contracts.ts'
import { currentLocale, localizedError } from './locale.ts'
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

// Preserve Error.message for existing consumers. Editors that stay mounted
// during a language change can render the code in the current locale.
class WorkspaceSaveError extends Error {
  readonly code: string

  constructor(code = 'workspace_save_failed') {
    super(localizedError(currentLocale.getState().language, '', code))
    this.code = code
  }
}

export function workspaceErrorCode(error: unknown) {
  return error instanceof WorkspaceSaveError ? error.code : 'workspace_save_failed'
}

export async function saveWorkspace<T>(props: ShellProps, key: string, value: T): Promise<void> {
  const settings = props.workspace
  if (!settings?.url) throw new WorkspaceSaveError()
  const previous = entry(settings, key)
  if (JSON.stringify(previous?.value) === JSON.stringify(value)) return
  const { response, data } = await requestJSON<Entry & { code?: string }>(settings.url, 'POST',
    { key, value, revision: previous?.revision ?? '0' }).catch(() => {
    throw new WorkspaceSaveError()
  })
  if (response.status === 409) throw new WorkspaceSaveError('workspace_changed')
  if (response.status === 422 && (data.code === 'workspace_too_large' || data.code === 'invalid_workspace')) {
    throw new WorkspaceSaveError(data.code)
  }
  if (!response.ok || !data.revision) throw new WorkspaceSaveError()
  local.set(settings, { ...local.get(settings), [key]: { revision: data.revision, value: data.value } })
}
