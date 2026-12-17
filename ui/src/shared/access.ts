import { laravelCSRFRejected } from './csrf.ts'
import type { AccessTab } from './accessTabs.ts'
import { confirmDiscard } from './editorGuard.ts'
import { panelURL } from './panelPath.ts'
import { confirmAction, type ConfirmationRequest } from './feedback.ts'
import { requestJSON } from './request.ts'

export const accessURL = panelURL('/access')

export interface AccessPrincipal { Namespace: string; Subject: string }
export interface AccessScope { kind: string; id: string }
export interface AccessRole { id: string; name: string; permissions: string[] | null }
export function matchingRoles(roles: AccessRole[], search: string) {
  const term = search.trim().toLowerCase()
  return term ? roles.filter(role =>
    [role.id, role.name, ...(role.permissions ?? [])].some(value => value.toLowerCase().includes(term))) : roles
}
export interface AccessAssignment { principal: AccessPrincipal; roleId: string; scope: AccessScope }
export interface AccessData {
  url?: string
  snapshot: {
    generation: string
    members: AccessPrincipal[] | null
    superusers?: AccessPrincipal[] | null
    roles: AccessRole[] | null
    assignments: AccessAssignment[] | null
  }
  permissions: string[] | null
  registeredPermissions: string[] | null
  writable: boolean
}

type AccessChange =
  | { operation: 'add_member' | 'remove_member'; principal: AccessPrincipal }
  | { operation: 'create_role' | 'delete_role'; role: AccessRole }
  | { operation: 'put_role'; role: AccessRole; removeDormantPermissions?: string[] }
  | { operation: 'assign_role' | 'revoke_role'; assignment: AccessAssignment }

const field = (form: FormData, name: string) => String(form.get(name) ?? '')

export function principalKey(principal: AccessPrincipal) {
  return JSON.stringify([principal.Namespace, principal.Subject])
}

export function principalLabel(principal: AccessPrincipal) {
  return principal.Namespace + '/' + principal.Subject
}

export function assignmentKey(assignment: AccessAssignment) {
  return JSON.stringify([principalKey(assignment.principal), assignment.roleId, assignment.scope.kind, assignment.scope.id])
}

export function assignmentsByMember(assignments: AccessAssignment[]) {
  const grouped = new Map<string, AccessAssignment[]>()
  for (const assignment of assignments) {
    const key = principalKey(assignment.principal)
    const existing = grouped.get(key)
    if (existing) existing.push(assignment)
    else grouped.set(key, [assignment])
  }
  return grouped
}

export function roleAssignments(snapshot: AccessData['snapshot'], filter?: string) {
  const assignments = snapshot.assignments ?? []
  const counts = new Map<string, number>()
  for (const { roleId } of assignments) counts.set(roleId, (counts.get(roleId) ?? 0) + 1)
  const role = snapshot.roles?.find(role => role.id === filter)
  const visible = filter === undefined ? assignments : role ? assignments.filter(a => a.roleId === filter) : []
  return { counts, role, visible }
}

export function memberChange(form: FormData): AccessChange {
  return { operation: 'add_member', principal: { Namespace: field(form, 'namespace'), Subject: field(form, 'subject') } }
}

export function rolePermissionState(saved: AccessRole | undefined, data: AccessData) {
  const assignable = data.permissions ?? []
  const registered = data.registeredPermissions ?? []
  const preserved: string[] = []
  const dormant: string[] = []
  for (const permission of saved?.permissions ?? []) {
    if (assignable.includes(permission)) continue
    if (registered.includes(permission)) preserved.push(permission)
    else dormant.push(permission)
  }
  return { preserved, dormant }
}

export function roleChange(form: FormData, editing?: AccessRole): AccessChange {
  const role = {
    id: editing?.id ?? field(form, 'roleId'),
    name: field(form, 'roleName'),
    permissions: form.getAll('permission').map(String),
  }
  if (!editing) return { operation: 'create_role', role }
  const removeDormantPermissions = form.getAll('removeDormantPermission').map(String)
  return {
    operation: 'put_role', role,
    ...(removeDormantPermissions.length ? { removeDormantPermissions } : {}),
  }
}

export function assignmentChange(form: FormData, members: AccessPrincipal[]): AccessChange | undefined {
  const member = members.find(principal => principalKey(principal) === field(form, 'principal'))
  const roleId = field(form, 'role')
  const mode = field(form, 'scopeMode')
  const scope = mode === 'panel' ? { kind: '', id: '' } : { kind: field(form, 'scopeKind'), id: field(form, 'scopeId') }
  if (!member || !roleId || (mode !== 'panel' && !(mode === 'limited' && scope.kind.trim() && scope.id.trim()))) return
  return { operation: 'assign_role', assignment: { principal: member, roleId, scope } }
}

type Message = { kind: 'success' | 'error'; text: string }
type AccessState = {
  data: AccessData
  drafts: AccessTab[]
  busy: boolean
  stale: boolean
  message?: Message
  version: number
}

const conflictMessage = 'Access changed. Reload the latest state before editing.'
const refreshMessage = 'Could not refresh the access list.'
const confirmedMessage = 'Access saved. Reload to see the latest state.'
const unconfirmedMessage = 'Could not confirm the save. Reload access before retrying.'

function writeMessage(status: number, code?: string, hostCSRFRejected?: boolean) {
  if (hostCSRFRejected) return 'This page expired. Reload it before retrying.'
  switch (code) {
    case 'access_conflict': return conflictMessage
    case 'access_role_exists': return 'A role with this ID already exists.'
    case 'access_last_manager': return 'At least one global access manager must remain.'
    case 'access_read_only': return 'The access provider is read-only.'
    case 'access_invalid': return 'Check the submitted fields.'
    default:
      if (status === 401) return 'Sign in to continue.'
      if (status === 403) return 'Access denied.'
      if (status === 419) return 'Your session expired. Sign in again before retrying.'
      return 'The operation could not be completed.'
  }
}

export function createAccessEditor(initial: AccessData) {
  const url = initial.url || accessURL
  let state: AccessState = { data: initial, drafts: [], busy: false, stale: false, version: 0 }
  const listeners = new Set<() => void>()

  function set(patch: Partial<AccessState>) {
    state = { ...state, ...patch }
    for (const listener of listeners) listener()
  }

  function markDraft(tab: AccessTab, edited = true) {
    if (state.drafts.includes(tab) === edited) return
    set({ drafts: edited ? [...state.drafts, tab] : state.drafts.filter(id => id !== tab) })
  }

  async function startRole(trigger: HTMLElement) {
    if (state.drafts.includes('roles') && !await confirmDiscard(trigger)) return false
    markDraft('roles', false)
    return true
  }

  async function load() {
    const { response, data } = await requestJSON<AccessData>(url, 'GET', undefined)
    if (!response.ok || !data.snapshot) return false
    set({
      data: {
        url,
        snapshot: data.snapshot,
        permissions: data.permissions ?? [],
        registeredPermissions: data.registeredPermissions ?? [],
        writable: data.writable === true,
      },
      drafts: [],
      stale: false,
      version: state.version + 1,
    })
    return true
  }

  async function refresh(trigger?: HTMLElement) {
    if (state.busy) return
    if (state.drafts.length && !await confirmDiscard(trigger)) return
    set({ busy: true, message: undefined })
    try {
      if (!await load()) set({ message: { kind: 'error', text: refreshMessage } })
    } catch {
      set({ message: { kind: 'error', text: refreshMessage } })
    } finally {
      set({ busy: false })
    }
  }

  async function submit(change: AccessChange | undefined) {
    if (!change || !state.data.writable || state.busy || state.stale) return
    // Saving reloads the entire catalogue, including forms on the other tabs.
    const source = change.operation === 'create_role' || change.operation === 'put_role' ? 'roles'
      : change.operation === 'add_member' ? 'members' : change.operation === 'assign_role' ? 'assignments' : undefined
    if (state.drafts.some(tab => tab !== source) && !await confirmDiscard()) return
    set({ busy: true, message: undefined })
    let committed = false
    try {
      const { response, data } = await requestJSON<{ code?: string }>(url, 'POST', {
        ...change, expectedGeneration: state.data.snapshot.generation,
      })
      if (response.status >= 500) throw new Error('Access write outcome unavailable')
      if (!response.ok) {
        const hostCSRFRejected = laravelCSRFRejected(response.status, name => response.headers.get(name))
        set({
          stale: data.code === 'access_conflict',
          message: { kind: 'error', text: writeMessage(response.status, data.code, hostCSRFRejected) },
        })
        return
      }
      committed = true
      const refreshed = await load()
      set({ stale: !refreshed, message: { kind: 'success', text: refreshed ? 'Access saved.' : confirmedMessage } })
    } catch {
      set({ stale: true, message: { kind: committed ? 'success' : 'error', text: committed ? confirmedMessage : unconfirmedMessage } })
    } finally {
      set({ busy: false })
    }
  }

  async function remove(change: AccessChange, confirmation: ConfirmationRequest) {
    const revision = state.version
    if (await confirmAction(confirmation) && revision === state.version) await submit(change)
  }

  return {
    getState: () => state,
    subscribe(listener: () => void) {
      listeners.add(listener)
      return () => { listeners.delete(listener) }
    },
    refresh,
    markDraft,
    startRole,
    submit,
    remove,
  }
}
