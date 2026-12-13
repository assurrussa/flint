import assert from 'node:assert/strict'
import test from 'node:test'

import { createMCPClients, grantView, type MCPClientsScreen } from '../src/shared/mcpClients.ts'

const screen: MCPClientsScreen = {
  clients: [
    { id: 'stock', name: 'Stock', revision: 'rev-a', resources: [{ key: 'products' }, { key: 'sellers' }] },
    { id: 'reports', name: 'Reports', revision: 'rev-b', resources: [{ key: 'products' }, { key: 'orders' }] },
  ],
  grants: [], resourceUrl: 'https://panel.example.test/mcp',
  canIssue: true, issueUrl: '/panel/settings/mcp-clients', pageSize: 25, back: '', backLabel: '',
}
const router = { on: () => () => {} }

test('switching clients or cancelling clears consent, even for shared resources', () => {
  const clients = createMCPClients(screen, router)
  clients.open()
  clients.select('products', true)
  clients.select('orders', true)
  clients.select('sellers', true)
  assert.deepEqual(clients.getState().resources, ['products', 'sellers'])
  clients.choose('reports')
  assert.deepEqual(clients.getState().resources, [])
  clients.select('sellers', true)
  clients.select('orders', true)
  assert.deepEqual(clients.getState().resources, ['orders'])
  clients.choose('stock')
  assert.deepEqual(clients.getState().resources, [])
  clients.select('products', true)
  clients.close()
  clients.open()
  assert.deepEqual(clients.getState().resources, [])
  clients.choose('unknown')
  assert.equal(clients.getState().client, undefined)
})

test('a grant submits the revision shown for the selected client, even when the resource is shared', async t => {
  const original = FormData
  Object.assign(globalThis, {
    HTMLFormElement: class extends EventTarget {},
    FormData: class extends original {
      constructor() {
        super()
        this.set('current', 'fixture')
      }
    },
  })
  t.after(() => {
    globalThis.FormData = original
    Reflect.deleteProperty(globalThis, 'HTMLFormElement')
  })
  const sent: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    sent.push(JSON.parse(String(init.body)))
    return Response.json({}, { status: 409 })
  })
  const clients = createMCPClients(screen, router)
  clients.open()
  const form = new HTMLFormElement()
  for (const client of ['reports', 'stock']) {
    clients.choose(client)
    clients.select('products', true)
    await clients.submit(form, null)
  }
  assert.deepEqual(sent, [
    { clientId: 'reports', revision: 'rev-b', resources: ['products'], current: 'fixture', code: '' },
    { clientId: 'stock', revision: 'rev-a', resources: ['products'], current: 'fixture', code: '' },
  ])
})

test('the issue form stays closed when unavailable or on a history page', () => {
  for (const extra of [{ canIssue: false }, { clients: [] }, { previousUrl: screen.issueUrl }]) {
    const clients = createMCPClients({ ...screen, ...extra }, router)
    clients.open()
    assert.equal(clients.getState().client, undefined)
  }
})

test('grant badges and last use distinguish warnings, revocation and expiry in both languages', () => {
  const row = { id: '123', name: 'Stock', clientId: 'stock', resources: ['products'],
    createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-31T00:00:00Z' }
  assert.equal(grantView({ ...row, status: 'active' }, 'en').lastUsed, 'Never used')
  const used = grantView({ ...row, status: 'active', lastUsedAt: '2026-12-04T15:30:00Z' }, 'ru')
  assert.match(used.lastUsed, /^Последнее обращение .*2026/)
  assert.equal(used.tone, 'success')
  for (const status of ['suspended', 'unavailable'] as const) {
    assert.equal(grantView({ ...row, status }, 'en').tone, 'warning')
  }
  assert.equal(grantView({ ...row, status: 'revoked' }, 'ru').status, 'Доступ отозван')
  assert.equal(grantView({ ...row, status: 'expired' }, 'ru').status, 'Срок доступа истёк')
})
