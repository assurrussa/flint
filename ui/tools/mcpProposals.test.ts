import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test from 'node:test'
import { setImmediate } from 'node:timers/promises'

import { currencyInputHint } from '../src/shared/list.ts'
import { createMCPKeys, mcpKeyView } from '../src/shared/mcpKeys.ts'
import { changeView, createMCPReview, proposalView } from '../src/shared/mcpProposals.ts'

const path = '/panel/mcp/proposals/p_123'
const proposal = {
  proposalId: 'p_123', operation: 'update', resource: 'demo-products', id: '17', keyName: 'Inventory',
  status: 'pending', createdAt: '2026-10-13T00:00:00Z', expiresAt: '2026-10-13T00:15:00Z', reviewPath: path,
  changes: [{ field: 'price', label: 'Price', before: '149900', after: '129900', currency: 'RUB', fractionDigits: 2 }],
  title: 'Desk mat', proof: 'review-only', applyUrl: path + '/apply', rejectUrl: path + '/reject',
} as const

await ensureLocale('ru')

test('MCP proposals require per-resource consent and removing a dependency clears only affected grants', () => {
  const keys = createMCPKeys({
    keys: [], resources: [
      { key: 'products', proposeCreate: ['name', 'seller'], createRequires: ['sellers'], proposeUpdate: ['price'] },
      { key: 'sellers' }, { key: 'orders' },
    ], canIssue: true, issueUrl: '/panel/settings/mcp-keys', pageSize: 25, back: '', backLabel: '',
  }, { on: () => () => {} })
  keys.open()
  keys.select('resources', 'products', true)
  keys.select('resources', 'orders', true)
  keys.select('proposeCreate', 'products', true)
  keys.select('proposeUpdate', 'orders', true)
  keys.select('resources', 'sellers', true)
  assert.deepEqual(keys.getState().proposeCreate, [])
  assert.deepEqual(keys.getState().proposeUpdate, [])
  keys.select('proposeCreate', 'products', true)
  keys.select('proposeUpdate', 'products', true)
  assert.deepEqual(keys.getState().proposeCreate, ['products'])
  keys.select('resources', 'sellers', false)
  keys.select('resources', 'sellers', true)
  assert.deepEqual(keys.getState().proposeCreate, [])
  assert.deepEqual(keys.getState().proposeUpdate, ['products'])
  keys.select('resources', 'products', false)
  keys.select('resources', 'products', true)
  assert.deepEqual(keys.getState().proposeUpdate, [])
  keys.select('proposeCreate', 'products', true)
  keys.close()
  keys.open()
  assert.deepEqual(keys.getState().proposeCreate, [])
  assert.deepEqual(keys.getState().resources, [])
  const view = mcpKeyView({
    id: '1', name: 'Prices', resources: ['products'], proposeUpdate: { products: ['price'] },
    createdAt: proposal.createdAt, expiresAt: proposal.expiresAt, status: 'active',
  }, 'en')
  assert.equal(view.create, '')
  assert.equal(view.update, 'products (price)')
})

test('MCP reviews identify the remote client separately from personal keys in both locales', () => {
  const client = { ...proposal, sourceKind: 'remote', sourceName: 'Pricing assistant', clientId: 'pricing' } as const
  assert.equal(proposalView(client, 'en').source, 'MCP client · Pricing assistant (pricing)')
  assert.equal(proposalView(client, 'ru').source, 'Клиент MCP · Pricing assistant (pricing)')
  assert.equal(proposalView(proposal, 'en').source, 'MCP key · Inventory')
  assert.equal(proposalView({ ...proposal, sourceKind: 'key', sourceName: 'Local' }, 'ru').source, 'Ключ MCP · Local')
})

test('MCP reviews display exact localized money, reference IDs, and plain integer input units', () => {
  const price = proposal.changes[0]
  const view = changeView(price, 'ru')
  assert.equal(view.before, new Intl.NumberFormat('ru', { style: 'currency', currency: 'RUB' }).format(1499))
  assert.equal(view.after, new Intl.NumberFormat('ru', { style: 'currency', currency: 'RUB' }).format(1299))
  assert.match(changeView({ ...price, after: '9007199254740993', fractionDigits: 3 }, 'en').after, /9,007,199,254,740\.993/)
  assert.equal(changeView({ field: 'seller', label: 'Seller', after: '42', displayAfter: 'Shop' }, 'en').after, 'Shop (#42)')
  assert.equal(proposalView(proposal, 'ru').record, 'demo-products #17')
  assert.equal(proposalView({ ...proposal, status: 'stale' }, 'ru').status, 'Устарело')
  assert.equal(currencyInputHint('RUB', 'ru'), 'Введите сумму в копейках.')
  assert.match(currencyInputHint('USD', 'en')!, /minor units of USD/)
  assert.equal(currencyInputHint(undefined, 'en'), undefined)
})

test('MCP review distinguishes cleared text, literal punctuation and invisible changes', () => {
  const row = (before: string, after: string) => changeView({ field: 'note', label: 'Note', before, after }, 'ru')
  const cleared = row('—', '')
  assert.equal(cleared.before, '"—"')
  assert.equal(cleared.after, '""')
  assert.equal(row('', '—').after, '"—"')
  for (const [before, after] of [
    ['a', 'a\u200b'], ['a\\u200b', 'a\u200b'], ['a\nb', 'a\\nb'], ['"', '\\'],
    ['a', ' a '], ['a b', 'a  b'], ['a b', 'a\u00a0b'], ['x', 'x\u202ey'],
    ['x', 'x\u0085'], ['x', 'x\u{e0061}'],
  ]) {
    const change = row(before, after)
    assert.notEqual(change.before, change.after)
    assert.equal(JSON.parse(change.before), before)
    assert.equal(JSON.parse(change.after), after)
    assert.doesNotMatch(change.after, /[^\S ]|[\p{Cc}\p{Cf}\p{Default_Ignorable_Code_Point}]/u)
  }
  assert.equal(row('x', ' x ').after, '"\\u0020x\\u0020"')
  assert.equal(row('a', 'Студийная лампа').after, 'Студийная лампа')
  assert.equal(changeView({ field: 'note', label: 'Note', after: '' }, 'en').after, '""')
  const seller = changeView({ field: 'seller', label: 'Seller', after: '42', displayAfter: 'Shop\u202e' }, 'en')
  assert.equal(seller.after, '"Shop\\u202e" (#42)')
})

test('a lost MCP decision response triggers a read only, even when another button is pressed', async t => {
  t.mock.timers.enable({ apis: ['Date'], now: Date.parse(proposal.createdAt) })
  const controller = createMCPReview(path)
  const calls: string[] = []
  const posted = Promise.withResolvers<Response>()
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    calls.push(init.method + ' ' + url)
    if (init.method === 'POST') {
      assert.deepEqual(JSON.parse(String(init.body)), { proof: proposal.proof })
      return posted.promise
    }
    return Response.json(calls.length === 1 ? proposal : { ...proposal, status: 'applied' })
  })
  await controller.decide('apply')
  assert.equal(calls.length, 0)
  await controller.refresh()
  assert.equal(controller.getState().canApply, true)
  assert.equal(JSON.stringify(controller.getState()).includes(proposal.proof), false)
  const request = controller.decide('apply')
  await controller.decide('apply')
  await controller.decide('reject')
  assert.equal(controller.getState().busy, true)
  posted.reject(new Error('connection interrupted'))
  await request
  assert.equal(controller.getState().review?.status, 'applied')
  assert.equal(controller.getState().canApply, false)
  assert.equal(controller.getState().canReject, false)
  await controller.decide('apply')
  assert.deepEqual(calls, ['GET ' + path, 'POST ' + path + '/apply', 'GET ' + path])
})

test('a revoked remote grant removes the private review and cannot resubmit the decision', async t => {
  t.mock.timers.enable({ apis: ['Date'], now: Date.parse(proposal.createdAt) })
  const calls: string[] = []
  const controller = createMCPReview(path)
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    calls.push(init.method!)
    if (calls.length === 1) return Response.json({ ...proposal, sourceKind: 'remote', sourceName: 'Stock', clientId: 'stock' })
    return Response.json({}, { status: init.method === 'POST' ? 403 : 404 })
  })
  await controller.refresh()
  assert.ok(controller.getState().canApply)
  await controller.decide('apply')
  assert.ok(controller.getState().error)
  assert.equal(controller.getState().review, undefined)
  await controller.decide('reject')
  assert.deepEqual(calls, ['GET', 'POST', 'GET'])
})

test('an MCP review refreshes conflicts, discards unavailable data, and ignores late credentials after leaving', async t => {
  t.mock.timers.enable({ apis: ['Date'], now: Date.parse(proposal.createdAt) })
  const win = new EventTarget()
  Object.defineProperty(globalThis, 'window', { configurable: true, value: win })
  t.after(() => Reflect.deleteProperty(globalThis, 'window'))
  const late = Promise.withResolvers<Response>()
  const responses = [
    Response.json(proposal), Response.json({}, { status: 409 }), Response.json({ ...proposal, status: 'stale' }),
    Response.json({}, { status: 404 }), late.promise,
  ]
  const calls: string[] = []
  const controller = createMCPReview(path)
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    calls.push(init.method + ' ' + url)
    return responses.shift()
  })
  const stop = controller.start()
  await setImmediate()
  await controller.decide('reject')
  assert.equal(calls[1], 'POST ' + path + '/reject')
  assert.equal(controller.getState().review?.status, 'stale')
  await controller.refresh()
  assert.equal(controller.getState().review, undefined)
  assert.ok(controller.getState().error)
  const request = controller.refresh()
  win.dispatchEvent(new Event('pagehide'))
  late.resolve(Response.json(proposal))
  await request
  assert.equal(controller.getState().review, undefined)
  await controller.decide('reject')
  assert.equal(calls.length, 5)
  stop?.()
})

test('expiry on an open proposal gets the latest server decision without making a write', async t => {
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'], now: Date.parse(proposal.expiresAt) - 1500 })
  const calls: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    calls.push(init.method!)
    return Response.json(calls.length === 1 ? proposal : { ...proposal, status: 'expired' })
  })
  const controller = createMCPReview(path)
  await controller.refresh()
  assert.equal(controller.getState().remaining, '0:02')
  t.mock.timers.tick(2000)
  await setImmediate()
  assert.deepEqual(calls, ['GET', 'GET'])
  assert.equal(controller.getState().review?.status, 'expired')
  assert.equal(controller.getState().canApply, false)
})

test('an MCP review arriving at expiry verifies the result before enabling either decision', async t => {
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'], now: Date.parse(proposal.expiresAt) })
  const final = Promise.withResolvers<Response>()
  const calls: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    calls.push(init.method!)
    return calls.length === 1 ? Response.json(proposal) : final.promise
  })
  const controller = createMCPReview(path)
  const loading = controller.refresh()
  await setImmediate()
  assert.equal(controller.getState().busy, true)
  assert.ok(!controller.getState().canApply && !controller.getState().canReject)
  await controller.decide('apply')
  final.resolve(Response.json({ ...proposal, status: 'expired' }))
  await loading
  assert.equal(controller.getState().review?.status, 'expired')
  assert.deepEqual(calls, ['GET', 'GET'])
})

test('a fast browser clock uses the fresh server date or stops after a single recheck', async t => {
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'], now: Date.parse(proposal.expiresAt) + 30_000 })
  const calls: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    calls.push(init.method!)
    const headers = calls.length === 4 ? { Date: new Date(Date.parse(proposal.expiresAt) - 2000).toUTCString() } : {}
    return Response.json(calls.length <= 4 ? proposal : { ...proposal, status: 'applied' }, { headers })
  })
  const controller = createMCPReview(path)
  await controller.refresh()
  t.mock.timers.tick(60_000)
  await controller.decide('reject')
  assert.equal(calls.length, 2)
  assert.ok(controller.getState().error)
  await controller.refresh()
  assert.equal(controller.getState().remaining, '0:02')
  assert.ok(controller.getState().canApply)
  t.mock.timers.tick(2000)
  await setImmediate()
  assert.equal(controller.getState().review?.status, 'applied')
  assert.deepEqual(calls, Array(5).fill('GET'))
})

test('MCP countdown follows the server even when the browser is an hour behind or partly ahead', async t => {
  const expires = Date.parse(proposal.expiresAt)
  const server = expires - 60_000
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'], now: server - 3_600_000 })
  const calls: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    calls.push(init.method!)
    if (calls.length % 2 === 0) return Response.json({ ...proposal, status: 'expired' })
    return Response.json(proposal, { headers: { Date: new Date(server).toUTCString() } })
  })
  for (const skew of [-3_600_000, 30_000]) {
    t.mock.timers.setTime(server + skew)
    const controller = createMCPReview(path)
    await controller.refresh()
    assert.equal(controller.getState().remaining, '1:00')
    t.mock.timers.tick(60_000)
    await setImmediate()
    assert.equal(controller.getState().review?.status, 'expired')
    await controller.decide('apply')
  }
  assert.deepEqual(calls, Array(4).fill('GET'))
})

test('a stale MCP response at the server deadline never enables a decision or loops', async t => {
  t.mock.timers.enable({ apis: ['Date', 'setTimeout'], now: Date.parse(proposal.createdAt) })
  const calls: string[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    calls.push(init.method!)
    if (calls.length > 2) throw new Error('Unexpected extra request')
    return Response.json(proposal, { headers: { Date: new Date(proposal.expiresAt).toUTCString() } })
  })
  const controller = createMCPReview(path)
  await controller.refresh()
  assert.ok(controller.getState().error)
  assert.ok(!controller.getState().canApply && !controller.getState().canReject)
  t.mock.timers.tick(60_000)
  await controller.decide('reject')
  assert.deepEqual(calls, ['GET', 'GET'])
})
