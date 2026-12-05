import assert from 'node:assert/strict'
import test from 'node:test'

import { createAccessEditor, roleChange, rolePermissionState, type AccessData } from '../src/shared/access.ts'

const accessData: AccessData = {
  snapshot: { generation: '9007199254740993', members: [], roles: [], assignments: [] },
  permissions: ['access.manage'],
  registeredPermissions: ['access.manage', 'reports.review'],
  writable: true,
}
const change = { operation: 'add_member', principal: { Namespace: 'staff', Subject: '42' } } as const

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

test('only registered delegated permissions are preserved when editing a role', () => {
  assert.deepEqual(rolePermissionState({
    id: 'manager', name: 'Manager', permissions: ['access.manage', 'reports.review', 'reports.retired'],
  }, accessData), { preserved: ['reports.review'], retired: ['reports.retired'] })
  assert.deepEqual(rolePermissionState(undefined, accessData), { preserved: [], retired: [] })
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
