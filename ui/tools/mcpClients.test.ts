import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test from 'node:test'

import { createMCPClients, grantView, type MCPClientsScreen } from '../src/shared/mcpClients.ts'

const screen: MCPClientsScreen = {
  clients: [
    { id: 'stock', name: 'Stock', revision: 'rev-a', resources: [
      { key: 'products', proposeCreate: ['name', 'seller', 'price'], createRequires: ['sellers'], proposeUpdate: ['price'] },
      { key: 'sellers' },
    ] },
    { id: 'reports', name: 'Reports', revision: 'rev-b', resources: [{ key: 'products' }, { key: 'orders' }] },
  ],
  grants: [], resourceUrl: 'https://panel.example.test/mcp',
  canIssue: true, issueUrl: '/panel/settings/mcp-clients', pageSize: 25, back: '', backLabel: '',
}
const router = { on: () => () => {} }

await ensureLocale('ru')

test('switching clients or cancelling clears consent, even for shared resources', () => {
  const clients = createMCPClients(screen, router)
  clients.open()
  clients.select('resources', 'products', true)
  clients.select('resources', 'orders', true)
  clients.select('resources', 'sellers', true)
  assert.deepEqual(clients.getState().resources, ['products', 'sellers'])
  clients.select('proposeCreate', 'products', true)
  clients.select('proposeUpdate', 'products', true)
  assert.deepEqual(clients.getState().proposeCreate, ['products'])
  assert.deepEqual(clients.getState().proposeUpdate, ['products'])
  clients.choose('reports')
  assert.deepEqual(clients.getState().resources, [])
  assert.deepEqual(clients.getState().proposeCreate, [])
  assert.deepEqual(clients.getState().proposeUpdate, [])
  clients.select('resources', 'sellers', true)
  clients.select('resources', 'orders', true)
  assert.deepEqual(clients.getState().resources, ['orders'])
  clients.choose('stock')
  assert.deepEqual(clients.getState().resources, [])
  clients.select('resources', 'products', true)
  clients.select('proposeUpdate', 'products', true)
  clients.close()
  clients.open()
  assert.deepEqual(clients.getState().resources, [])
  assert.deepEqual(clients.getState().proposeUpdate, [])
  clients.choose('unknown')
  assert.equal(clients.getState().client, undefined)
})

test('remote creation requires explicit consent after every dependent read change', () => {
  const clients = createMCPClients(screen, router)
  clients.open()
  clients.select('resources', 'products', true)
  clients.select('proposeCreate', 'products', true)
  clients.select('proposeUpdate', 'products', true)
  clients.select('resources', 'sellers', true)
  assert.deepEqual(clients.getState().proposeCreate, [])
  clients.select('proposeCreate', 'products', true)
  clients.select('proposeUpdate', 'sellers', true)
  assert.deepEqual(clients.getState().proposeCreate, ['products'])
  clients.select('resources', 'sellers', false)
  clients.select('resources', 'sellers', true)
  assert.deepEqual(clients.getState().proposeCreate, [])
  assert.deepEqual(clients.getState().proposeUpdate, ['products'])
  clients.select('resources', 'products', false)
  clients.select('resources', 'products', true)
  assert.deepEqual(clients.getState().proposeUpdate, [])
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
    clients.select('resources', 'products', true)
    if (client === 'reports') clients.select('proposeUpdate', 'products', true)
    await clients.submit(form, null)
  }
  clients.select('proposeUpdate', 'products', true)
  await clients.submit(form, null)
  clients.select('resources', 'sellers', true)
  clients.select('proposeCreate', 'products', true)
  await clients.submit(form, null)
  assert.deepEqual(sent, [
    { clientId: 'reports', revision: 'rev-b', resources: ['products'], current: 'fixture', code: '' },
    { clientId: 'stock', revision: 'rev-a', resources: ['products'], current: 'fixture', code: '' },
    { clientId: 'stock', revision: 'rev-a', resources: ['products'], proposeUpdate: ['products'], current: 'fixture', code: '' },
    { clientId: 'stock', revision: 'rev-a', resources: ['products', 'sellers'], proposeCreate: ['products'],
      proposeUpdate: ['products'], current: 'fixture', code: '' },
  ])
})

test('the issue form stays closed when unavailable or on a history page', () => {
  for (const extra of [{ canIssue: false }, { clients: [] }, { previousUrl: screen.issueUrl }]) {
    const clients = createMCPClients({ ...screen, ...extra }, router)
    clients.open()
    assert.equal(clients.getState().client, undefined)
  }
})

test('only active grants show proposal permissions even when the previous fields are still in memory', () => {
  const grant = {
    id: '123', name: 'Stock', clientId: 'stock', resources: ['products'],
    createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-31T00:00:00Z',
    proposeCreate: { products: ['name', 'price'] }, proposeUpdate: { products: ['price'] },
  }
  const active = grantView({ ...grant, status: 'active' }, 'en')
  assert.equal(active.create, 'products (name, price)')
  assert.equal(active.update, 'products (price)')
  for (const status of ['revoked', 'expired', 'suspended', 'unavailable', 'invalid'] as const) {
    const view = grantView({ ...grant, status }, 'en')
    assert.equal(view.create, '')
    assert.equal(view.update, '')
  }
})

test('grant badges and last use distinguish warnings, revocation and expiry in both languages', () => {
  const row = { id: '123', name: 'Stock', clientId: 'stock', resources: ['products'],
    createdAt: '2026-12-01T00:00:00Z', expiresAt: '2026-12-31T00:00:00Z' }
  assert.equal(grantView({ ...row, status: 'active' }, 'en').lastUsed, 'Never used')
  const pricing = grantView({ ...row, status: 'active', proposeUpdate: { products: ['price'] } }, 'en')
  assert.equal(pricing.update, 'products (price)')
  assert.equal(pricing.create, '')
  const used = grantView({ ...row, status: 'active', lastUsedAt: '2026-12-04T15:30:00Z' }, 'ru')
  assert.match(used.lastUsed, /^Последнее обращение .*2026/)
  assert.equal(used.tone, 'success')
  for (const status of ['suspended', 'unavailable'] as const) {
    assert.equal(grantView({ ...row, status }, 'en').tone, 'warning')
  }
  assert.equal(grantView({ ...row, status: 'revoked' }, 'ru').status, 'Доступ отозван')
  assert.equal(grantView({ ...row, status: 'expired' }, 'ru').status, 'Срок доступа истёк')
})
