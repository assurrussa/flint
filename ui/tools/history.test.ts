import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test from 'node:test'
import {
  auditFilterError, auditInvalidField, auditPeriod, secondaryAuditFilter, auditGrid, auditSuggestions, createHistory, createViewReporter,
  eventActor, eventTitle, versionLabel,
} from '../src/shared/history.ts'
import { display } from '../src/shared/list.ts'

const url = '/office/products/12/history'
const first = {
  id: '9007199254740993', revision: '1', version: true, kind: 'record.created',
  actor: 'customer/7', source: 'api', createdAt: '2026-02-04T08:00:00Z',
}
const second = { ...first, id: '9007199254741002', revision: '2', kind: 'record.updated' }
const attached = { ...first, id: '9007199254741000', kind: 'relation.attached', version: false }
const page = { entries: [second, attached, first], revision: '2', compareUrl: url + '/diff', restoreUrl: url + '/restore' }
const price = { key: 'price', label: 'Price', before: '2', after: '1' }

await ensureLocale('ru')

test('reporting views is opt-in and runs once per opening even on failure', async t => {
  const report = createViewReporter()
  const requests: string[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    requests.push(url)
    assert.equal(init.method, 'POST')
    assert.equal(init.body, '{}')
    throw new Error('unavailable')
  })
  const row = { id: '8', historyViewUrl: '/office/products/8/view' }
  report({ id: '7' })
  report(row)
  report({ ...row })
  report(null)
  report(row)
  await Promise.resolve()
  assert.deepEqual(requests, [row.historyViewUrl, row.historyViewUrl])
})

test('history is lazy, preserves exact IDs across cursor pages, and compares versions only', async t => {
  const requests: string[] = []
  t.mock.method(globalThis, 'fetch', async (target: string, init: RequestInit) => {
    requests.push(target)
    assert.equal(init.cache, 'no-store')
    if (target === url) return Response.json({ ...page, entries: [second, attached], next: 'batch+2' })
    if (target === url + '?cursor=batch%2B2') return Response.json({ ...page, entries: [first] })
    return Response.json({ changes: [price] })
  })
  const reader = createHistory(url, () => assert.fail())
  assert.deepEqual(requests, [])
  await reader.load()
  assert.equal(reader.getState().from, '')
  assert.equal(reader.getState().to, second.id)
  await reader.load(reader.getState().page?.next)
  assert.deepEqual(reader.getState().page?.entries, page.entries)
  assert.equal(reader.getState().from, first.id)
  await reader.compare()
  assert.deepEqual(reader.getState().comparison, [price])
  reader.select('to', first.id)
  assert.equal(reader.getState().comparison, undefined)
  await reader.compare()
  assert.deepEqual(requests, [url, url + '?cursor=batch%2B2', page.compareUrl + '?from=' + first.id + '&to=' + second.id])
})

test('loading older entries retains checked fields only for an unchanged restoration target', async t => {
  let current = page
  t.mock.method(globalThis, 'fetch', async (target: string) => {
    if (target.startsWith(page.restoreUrl)) return Response.json({ revision: '2', changes: [price] })
    return Response.json(target === url ? current : { ...current, entries: [] })
  })
  const reader = createHistory(url, () => assert.fail())
  for (const changed of [{ ...page, revision: '3' }, { ...page, restoreUrl: '' }]) {
    current = page
    await reader.load()
    await reader.preview(first.id)
    reader.toggle('price')
    await reader.load('older')
    assert.deepEqual(reader.getState().preview?.fields, ['price'])
    current = changed
    await reader.load('oldest')
    assert.equal(reader.getState().preview, undefined)
  }
})

test('disposal and a more recent request prevent an old response from revealing stale data', async t => {
  const requests: { source: PromiseWithResolvers<Response>, signal: AbortSignal }[] = []
  t.mock.method(globalThis, 'fetch', (_target: string, init: RequestInit) => {
    const source = Promise.withResolvers<Response>()
    requests.push({ source, signal: init.signal! })
    return source.promise
  })
  const reader = createHistory(url, () => assert.fail())
  const stop = reader.subscribe(() => {})
  const stale = reader.load()
  const fresh = reader.load()
  assert.ok(requests[0].signal.aborted)
  requests[1].source.resolve(Response.json(page))
  await fresh
  const preview = reader.preview(first.id)
  requests[2].source.resolve(new Response(null, { status: 403 }))
  await preview
  assert.equal(reader.getState().page, undefined)
  requests[0].source.resolve(Response.json(page))
  await stale
  assert.equal(reader.getState().page, undefined)
  const reload = reader.load()
  stop()
  assert.ok(requests[3].signal.aborted)
  requests[3].source.resolve(Response.json(page))
  await reload
  assert.equal(reader.getState().page, undefined)
})

test('a read-only timeline can be compared, but never advertises or submits a restoration', async t => {
  const reader = createHistory(url, () => assert.fail())
  const requests: string[] = []
  t.mock.method(globalThis, 'fetch', async (target: string) => {
    requests.push(target)
    return Response.json(target === url ? { ...page, restoreUrl: undefined } : { changes: [price] })
  })
  await reader.load()
  await reader.compare()
  assert.deepEqual(reader.getState().comparison, [price])
  await reader.preview(first.id)
  reader.toggle('price')
  await reader.restore()
  assert.equal(reader.getState().preview, undefined)
  assert.deepEqual(requests, [url, page.compareUrl + '?from=' + first.id + '&to=' + second.id])
})

for (const status of [200, 409]) {
  test('restore uses the preview revision, only checked fields and a single write on HTTP ' + status, async t => {
    let refreshes = 0
    const reader = createHistory(url, () => refreshes++)
    const stop = reader.subscribe(() => {})
    const writes: unknown[] = []
    let loads = 0
    t.mock.method(globalThis, 'fetch', async (target: string, init: RequestInit) => {
      if (target === url) {
        loads++
        return Response.json({ ...page, revision: loads > 1 ? '4' : '2' })
      }
      if (target === page.restoreUrl + '?version=' + first.id) {
        return Response.json({ revision: '3', changes: [price, { ...price, key: 'name' }] })
      }
      assert.equal(target, page.restoreUrl)
      assert.equal(init.method, 'POST')
      writes.push(JSON.parse(String(init.body)))
      return Response.json({ ok: status === 200 }, { status })
    })
    await reader.load()
    await reader.preview(first.id)
    reader.toggle('private')
    await reader.restore()
    assert.equal(writes.length, 0)
    reader.toggle('price')
    await Promise.all([reader.restore(), reader.restore()])
    assert.equal(reader.getState().preview, undefined)
    assert.equal(reader.getState().page?.revision, '4')
    assert.match(reader.getState().notice!, status === 200 ? /restored/ : /changed/)
    assert.deepEqual(writes, [{ version: first.id, revision: '3', fields: ['price'] }])
    assert.equal(refreshes, 1)
    assert.equal(loads, 2)
    stop()
  })
}

test('audit grid projects only summary fields and uses stable, translated event names', () => {
  const event = { ...second, resource: 'products', recordId: '12', outcome: 'success', changes: [price], metadata: { note: 'private' } }
  const data = auditGrid({ url: '/audit', entries: [event] }, 'ru')
  assert.equal(data.label, 'Журнал аудита')
  assert.equal(data.rows[0].id, second.id)
  assert.equal(data.rows[0].values.event, 'Запись изменена')
  assert.doesNotMatch(JSON.stringify(data.rows), /private|price/)
  assert.equal(eventTitle({ ...second, kind: 'constructor' }, 'ru'), 'constructor')
  const restored = { ...second, kind: 'record.version_restored', action: 'restore_version' }
  assert.equal(eventTitle(restored, 'en'), 'Version restored')
  assert.equal(eventTitle({ ...restored, restoredFrom: '8' }, 'ru'), 'Восстановлено из версии №8')
  assert.equal(versionLabel(first, 'ru'), 'Версия 1')
})

test('export summaries describe collection size without exposing private metadata or inventing a row ID', () => {
  const event = { ...first, kind: 'resource.export', resource: 'demo-orders', recordId: '', outcome: 'success',
    exportFormat: 'xlsx', exportRows: 0, metadata: { search: 'private' } }
  const data = auditGrid({ url: '/audit', entries: [event] }, 'en')
  assert.equal(data.rows[0].values.event, 'Export · XLSX · 0 records')
  assert.equal(data.rows[0].values.record, 'demo-orders')
  assert.doesNotMatch(JSON.stringify(data.rows), /private/)
  assert.equal(eventTitle({ ...event, exportFormat: 'csv', exportRows: 21 }, 'ru'), 'Экспорт · CSV · 21 запись')
  assert.equal(eventTitle({ ...event, exportRows: 1, exportSkipped: 2 }, 'ru'), 'Экспорт · XLSX · 1 запись · Пропущено 2')
  assert.equal(eventTitle({ ...event, exportRows: undefined, outcome: 'denied' }, 'en'), 'Export · XLSX')
  assert.equal(eventTitle({ ...event, kind: 'record.created' }, 'en'), 'Record created')
})

test('timeline and audit use localized labels without changing source and outcome keys', () => {
  for (const [source, sourceLabel, outcome, outcomeLabel] of [
    ['panel', 'Админка', 'success', 'Успешно'],
    ['api', 'API', 'denied', 'Отказано'],
    ['queue', 'Очередь', 'error', 'Ошибка'],
    ['cli', 'Командная строка', 'success', 'Успешно'],
    ['gateway', 'gateway', 'external', 'external'],
  ]) {
    const event = { ...first, source, outcome, resource: 'products', recordId: '12' }
    assert.equal(eventActor(event, 'ru'), [first.actor, sourceLabel, outcomeLabel].join(' · '))
    const row = auditGrid({ url: '/audit', entries: [event] }, 'ru').rows[0]
    assert.equal(row.values.source, sourceLabel)
    assert.equal(row.values.outcome, outcomeLabel)
  }
  assert.deepEqual(auditSuggestions('source', 'ru')?.[0], { value: 'panel', label: 'Админка' })
  assert.deepEqual(auditSuggestions('outcome', 'ru')?.[0], { value: 'success', label: 'Успешно' })
})

test('advanced filters preserve UTC day boundaries and direct focus to invalid input', () => {
  assert.equal(secondaryAuditFilter('recordId'), true)
  assert.equal(secondaryAuditFilter('actor'), false)
  assert.equal(auditInvalidField({ actor: '42' }), 'actor')
  assert.equal(auditInvalidField({ from: '2026-12-19', until: '2026-12-18' }), 'until')
  assert.equal(auditPeriod({}, 'en'), '')
  const bounds = auditPeriod({ from: '2026-12-17', until: '2026-12-17' }, 'ru').split(' – ')
  assert.equal(bounds.length, 2)
  assert.notEqual(bounds[0], bounds[1])
  assert.match(bounds[0], /2026/)
})

test('audit filters accept inclusive date ranges and require a namespaced actor', () => {
  assert.equal(auditFilterError({ actor: 'flint-admin/7', from: '2026-02-03', until: '2026-02-03' }), '')
  for (const actor of ['staff', 'staff/', '/7']) assert.ok(auditFilterError({ actor }))
  assert.ok(auditFilterError({ from: '2026-02-04', until: '2026-02-03' }))
})

test('history amounts preserve individual minor units, signs and empty values', () => {
  assert.equal(display('9007199254740993', 'en', 'USD'), '$90,071,992,547,409.93')
  assert.match(display('-1', 'ru', 'RUB'), /-0,01/)
  assert.equal(display('', 'ru', 'RUB'), '—')
})

test('a cursor from an older revision reloads from the top before offering comparisons', async t => {
  const requests: string[] = []
  const latest = { ...second, id: '9007199254741003', revision: '3' }
  t.mock.method(globalThis, 'fetch', async (target: string) => {
    requests.push(target)
    if (requests.length === 1) return Response.json({ ...page, entries: [second], next: 'batch' })
    if (target.includes('cursor=')) return Response.json({ ...page, revision: '3', entries: [first] })
    return Response.json({ ...page, revision: '3', entries: [latest, second] })
  })
  const history = createHistory(url, () => {})
  await history.load()
  await history.load('batch')
  const current = history.getState()
  assert.deepEqual(requests, [url, url + '?cursor=batch', url])
  assert.deepEqual(current.page?.entries, [latest, second])
  assert.equal(current.from, second.id)
  assert.equal(current.to, latest.id)
})

test('invalid comparison or preview payloads are errors, never a report of no differences', async t => {
  t.mock.method(globalThis, 'fetch', async (target: string) => {
    if (target === url) return Response.json(page)
    return Response.json({ revision: '2' })
  })
  const history = createHistory(url, () => {})
  await history.load()
  await history.compare()
  assert.ok(history.getState().error)
  assert.equal(history.getState().comparison, undefined)
  await history.load()
  await history.preview(first.id)
  assert.ok(history.getState().error)
  assert.equal(history.getState().preview, undefined)
})

test('loss of the restore response reloads the record and history without resubmitting', async t => {
  let writes = 0
  let refreshes = 0
  t.mock.method(globalThis, 'fetch', async (target: string, init: RequestInit) => {
    if (init.method === 'POST') {
      writes++
      throw new TypeError('offline')
    }
    if (target === url) return Response.json({ ...page, revision: writes ? '3' : '2' })
    return Response.json({ revision: '2', changes: [price] })
  })
  const history = createHistory(url, () => refreshes++)
  const stop = history.subscribe(() => {})
  await history.load()
  await history.preview(first.id)
  history.toggle('price')
  await history.restore()
  assert.equal(history.getState().notice, 'Could not confirm restoration. Review the current version.')
  assert.equal(history.getState().page?.revision, '3')
  assert.equal(history.getState().preview, undefined)
  assert.equal(writes, 1)
  assert.equal(refreshes, 1)
  stop()
})
