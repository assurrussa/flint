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

export function matchingAdministrators(accounts: LocalAdministrator[], search: string) {
  const term = search.trim().toLowerCase()
  return term ? accounts.filter(account =>
    [account.displayName, account.email, 'flint-admin/' + account.id].some(value => value.toLowerCase().includes(term))) : accounts
}
