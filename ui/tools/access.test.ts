import assert from 'node:assert/strict'
import test from 'node:test'

import { assignmentChange, createAccessEditor, matchingRoles, principalKey, roleAssignments, roleChange, rolePermissionState, type AccessData } from '../src/shared/access.ts'
import { matchingAdministrators } from '../src/shared/administrators.ts'

import { groupSelection, permissionGroups, selectedChoices, visibleChoices, withChoices } from '../src/shared/accessPermissions.ts'
import { ensureLocale, translate } from '../src/shared/locale.ts'

const accessData: AccessData = {
  snapshot: { generation: '9007199254740993', members: [], roles: [], assignments: [] },
  permissions: ['access.manage'],
  registeredPermissions: ['access.manage', 'reports.review'],
  writable: true,
}
const change = { operation: 'add_member', principal: { Namespace: 'staff', Subject: '42' } } as const

test('role and administrator lookup filters only the provided lists without mutating them', () => {
  const roles = [{ name: 'Читатель', id: 'reader', permissions: null }, { name: 'Manager', id: 'ops', permissions: ['access.manage'] }]
  assert.deepEqual(matchingRoles(roles, ' ЧИТ '), [roles[0]])
  assert.deepEqual(matchingRoles(roles, 'reader'), [roles[0]])
  assert.deepEqual(matchingRoles(roles, 'ACCESS.'), [roles[1]])
  const staff = [{ id: '7', displayName: 'Сергей', email: 'staff@example.test', roles: null, member: false, owner: false }]
  assert.deepEqual(matchingAdministrators(staff, 'СЕР'), staff)
  assert.deepEqual(matchingAdministrators(staff, ' staff@ '), staff)
  assert.deepEqual(matchingAdministrators(staff, 'flint-admin/7'), staff)
  assert.equal(matchingAdministrators(staff, 'flint-admin/1').length, 0)
  assert.equal(staff.length, 1)
})

test('role filters count separate grants, including two scopes for one member, and fail closed on missing roles', () => {
  const principal = change.principal
  const global = { kind: '', id: '' }
  const snapshot = {
    ...accessData.snapshot,
    roles: ['admin', 'reader'].map(id => ({ id, name: 'Shared name', permissions: [] })),
    assignments: [
      { roleId: 'reader', principal, scope: global },
      { roleId: 'reader', principal, scope: { kind: 'store', id: '46' } },
      { roleId: 'admin', principal, scope: global },
    ],
  }
  const { visible, counts } = roleAssignments(snapshot, 'reader')
  assert.deepEqual(visible, snapshot.assignments.slice(0, 2))
  assert.equal(counts.get('reader'), 2)
  assert.equal(counts.get('admin'), 1)
  assert.deepEqual(roleAssignments(snapshot, 'retired').visible, [])
  assert.deepEqual(roleAssignments(snapshot, '').visible, [])
  assert.equal(roleAssignments(snapshot).visible.length, 3)
})

test('a cancelled refresh or a save on another tab keeps every draft and sends no request', async t => {
  const requests = t.mock.method(globalThis, 'fetch', async () => Response.json(accessData))
  const editor = createAccessEditor(accessData)
  editor.markDraft('roles')
  editor.markDraft('members')
  await editor.refresh()
  await editor.submit(change)
  assert.equal(requests.mock.callCount(), 0)
  assert.equal(editor.getState().version, 0)
  editor.markDraft('roles', false)
  assert.deepEqual(editor.getState().drafts, ['members'])
})

test('conflict blocks another mutation until the editor reads the authoritative revision', async t => {
  Object.defineProperty(globalThis, 'document', {
    configurable: true, value: { querySelector: () => null },
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  const updated = { ...accessData, snapshot: { ...accessData.snapshot, generation: '9007199254740994' } }
  const requests = t.mock.method(globalThis, 'fetch', async (_url: string, request: RequestInit) => {
    if (request.method === 'GET') return Response.json(updated)
    const body = JSON.parse(String(request.body))
    if (body.expectedGeneration === accessData.snapshot.generation) {
      return Response.json({ code: 'access_conflict' }, { status: 409 })
    }
    assert.equal(body.expectedGeneration, updated.snapshot.generation)
    return Response.json({ generation: '9007199254740995' })
  })
  const editor = createAccessEditor(accessData)

  await editor.submit(change)
  assert.equal(editor.getState().stale, true)
  await editor.submit(change)
  assert.equal(requests.mock.callCount(), 1)

  await editor.refresh()
  assert.equal(editor.getState().stale, false)
  await editor.submit(change)
  assert.equal(editor.getState().message?.text, 'Access saved.')
  assert.equal(requests.mock.callCount(), 4)
})

test('a failed refresh after a confirmed write reports the commit and blocks repeated writes', async t => {
  Object.defineProperty(globalThis, 'document', {
    configurable: true, value: { querySelector: () => null },
  })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  const requests = t.mock.method(globalThis, 'fetch', async (_url: string, request: RequestInit) => {
    if (request.method === 'POST') return Response.json({ generation: '9007199254740994' })
    return new Response(null, { status: 403 })
  })
  const editor = createAccessEditor(accessData)
  await editor.submit(change)
  assert.equal(editor.getState().message?.text, 'Access saved. Reload to see the latest state.')
  assert.equal(editor.getState().stale, true)
  await editor.submit(change)
  assert.equal(requests.mock.callCount(), 2)
})

test('delegated and inactive permissions are kept separately when editing a role', () => {
  assert.deepEqual(rolePermissionState({
    id: 'manager', name: 'Manager', permissions: ['access.manage', 'reports.review', 'reports.inactive'],
  }, accessData), { preserved: ['reports.review'], dormant: ['reports.inactive'] })
  assert.deepEqual(rolePermissionState(undefined, accessData), { preserved: [], dormant: [] })
})

test('role edits send inactive removals only when explicitly selected', () => {
  const role = { id: 'manager', name: 'Manager', permissions: ['access.manage', 'reports.inactive'] }
  const form = new FormData()
  form.set('roleId', 'manager')
  form.set('roleName', 'Manager')
  form.set('permission', 'access.manage')
  const saved = { ...role, permissions: ['access.manage'] }
  assert.deepEqual(roleChange(form, role), { operation: 'put_role', role: saved })
  form.set('removeDormantPermission', 'reports.inactive')
  assert.deepEqual(roleChange(form, role), {
    operation: 'put_role', role: saved, removeDormantPermissions: ['reports.inactive'],
  })
  assert.deepEqual(roleChange(form), { operation: 'create_role', role: saved })
})

test('a duplicate role ID does not disable the create form or turn it into an edit', async t => {
  Object.defineProperty(globalThis, 'document', { configurable: true, value: { querySelector: () => null } })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  const form = new FormData()
  form.set('roleId', 'editor')
  form.set('roleName', 'Editor')
  const requests = t.mock.method(globalThis, 'fetch', async (_url: string, request: RequestInit) => {
    if (request.method === 'GET') return Response.json(accessData)
    const body = JSON.parse(String(request.body))
    assert.equal(body.operation, 'create_role')
    return body.role.id === 'editor'
      ? Response.json({ code: 'access_role_exists' }, { status: 409 })
      : Response.json({ generation: '9007199254740994' })
  })
  const editor = createAccessEditor(accessData)
  await editor.submit(roleChange(form))
  assert.equal(editor.getState().message?.text, 'A role with this ID already exists.')
  assert.equal(editor.getState().stale, false)
  assert.equal(editor.getState().data.snapshot.generation, accessData.snapshot.generation)
  form.set('roleId', 'new-editor')
  await editor.submit(roleChange(form))
  assert.equal(editor.getState().message?.text, 'Access saved.')
  assert.equal(requests.mock.callCount(), 3)
})

test('the chooser groups exact keys and marks partial without including delegated or retired rights', async () => {
  await ensureLocale('ru')
  const keys = ['resource.catalog.items.list', 'resource.catalog.items.update', 'resource.catalog.items.list', 'standalone', '__proto__.edit']
  const groups = permissionGroups(keys, (text, values) => translate('ru', text, values))
  assert.deepEqual(groups.map(group => group.key), ['resource.catalog.items', '', '__proto__'])
  const items = groups[0]!
  assert.deepEqual(items.choices.map(choice => choice.key), keys.slice(0, 2))
  const partial = selectedChoices(keys, [keys[0]!, 'outside.catalog', 'delegated.review'])
  assert.deepEqual(groupSelection(items, partial), { count: 1, state: 'partial' })
  assert.deepEqual(Array.from(partial), [keys[0]])
  assert.deepEqual(visibleChoices(items, 'изменить').map(choice => choice.key), [keys[1]])
  assert.deepEqual(visibleChoices(items, 'never-matches'), [])
  const full = withChoices(new Set([...partial, 'standalone']), items.choices.map(choice => choice.key), true)
  assert.deepEqual(groupSelection(items, full), { count: 2, state: 'all' })
  const none = withChoices(full, items.choices.map(choice => choice.key), false)
  assert.deepEqual(groupSelection(items, none), { count: 0, state: 'none' })
  assert.deepEqual(Array.from(none), ['standalone'])
})

test('assigning requires an explicit target and never broadens an incomplete scope to panel-wide', () => {
  const member = { Namespace: 'host', Subject: '42' }, form = new FormData()
  form.set('principal', principalKey(member))
  form.set('role', 'operator')
  const assign = () => assignmentChange(form, [member])
  assert.equal(assign(), undefined)
  form.set('scopeMode', 'limited')
  form.set('scopeKind', 'project')
  assert.equal(assign(), undefined)
  form.set('scopeId', '42')
  assert.deepEqual(assign(), { operation: 'assign_role', assignment: { principal: member, roleId: 'operator', scope: { kind: 'project', id: '42' } } })
  form.set('scopeMode', 'panel')
  assert.deepEqual(assign(), { operation: 'assign_role', assignment: { principal: member, roleId: 'operator', scope: { kind: '', id: '' } } })
})
