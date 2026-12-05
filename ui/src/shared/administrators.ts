import type { AccessScope } from './access.ts'

export interface LocalAdministrator {
  id: string
  email: string
  displayName: string
  member: boolean
  owner: boolean
  roles: { id: string; name: string; scope: AccessScope }[] | null
}

export function administratorRoleKey(role: NonNullable<LocalAdministrator['roles']>[number]) {
  return JSON.stringify([role.id, role.scope.kind, role.scope.id])
}
