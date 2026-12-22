import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import { setImmediate } from 'node:timers/promises'
import test from 'node:test'

import type { ListProps } from '../src/shared/contracts.ts'
import { createImportPreview, importView } from '../src/shared/importPreview.ts'
import { createListExport } from '../src/shared/listExport.ts'
import { createOperations, operationView, type Operation } from '../src/shared/operations.ts'

const operation: Operation = {
  id: 'op1', kind: 'export', status: 'queued', resource: 'orders', format: 'csv', attempt: 1,
  processed: 0, rows: 0, skipped: 0, createdAt: '2026-12-13T12:00:00Z', unread: false,
}
const center = { url: '/panel/operations', active: 1, unread: 0 }
const preview: Operation = {
  ...operation, kind: 'import.preview', status: 'ready', previewUrl: '/review', applyUrl: '/apply', remapUrl: '/remap',
}
const options = { url: preview.previewUrl!, operation: preview, applyUrl: preview.applyUrl, formats: [] }
const data = {
  ready: true, headers: ['Name', 'SKU'], fields: [{ key: 'name', label: 'Name' }], sample: ['Lamp', 'abc'],
  mapping: { name: 1 }, total: 1, create: 1, update: 0, conflicts: 0, invalid: 0, errorCount: 0, errors: [],
  rows: [{ number: 2, status: 'create', values: { name: 'Lamp' } }], canApply: true,
}
const accepted = (op = operation) => Response.json(op, { status: 202 })

await ensureLocale('ru')

test('queue export retains query, projection and IDs with a stable key across a lost response', async t => {
  const list: ListProps = {
    resource: { key: 'orders', title: 'Orders', fields: [], url: '/panel/orders', canCreate: false },
    exportQueueUrl: '/panel/orders/export/queue?sort=-id&filter.status=open', exportFormats: ['csv', 'xlsx'],
    exportUrl: '/panel/orders/export', exportContext: 'scope', exportMaxSelected: 500, page: 1, pageSize: 25, total: 200,
  }
  const calls: { url: string, body: URLSearchParams, key: string }[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    calls.push({ url, body: init.body as URLSearchParams, key: new Headers(init.headers).get('Idempotency-Key')! })
    if (calls.length === 1) throw new Error('lost response')
    return accepted()
  })
  const exporter = createListExport()
  exporter.apply(['total', 'id'])
  exporter.start()
  await exporter.queue(list, 'csv')
  await exporter.queue({ ...list, exportQueueUrl: undefined }, 'csv')
  exporter.toggle(['9007199254740993', '2'], true, 500)
  await exporter.queue({ ...list, exportMaxSelected: 1 }, 'csv')
  assert.equal(calls.length, 0)
  await exporter.queue(list, 'csv')
  assert.equal(exporter.getState().error, true)
  await exporter.queue(list, 'csv')
  assert.equal(exporter.getState().error, false)
  assert.ok(calls[0].key)
  assert.equal(calls[0].key, calls[1].key)
  assert.equal(calls[1].url, list.exportQueueUrl)
  assert.deepEqual(Object.fromEntries(calls[1].body), {
    format: 'csv', mode: 'selected', ids: '["9007199254740993","2"]', exportContext: 'scope', fields: '["total","id"]',
  })
  await exporter.queue(list, 'csv')
  assert.notEqual(calls[1].key, calls[2].key)
  exporter.exit()
  await exporter.queue(list, 'xlsx')
  assert.deepEqual(Object.fromEntries(calls[3].body), { format: 'xlsx', fields: '["total","id"]' })
})

test('operations poll only active work, pause hidden tabs, resume and paginate using server URLs', async t => {
  const tab = Object.assign(new EventTarget(), { hidden: false, querySelector: () => null })
  Object.defineProperty(globalThis, 'document', { configurable: true, value: tab })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const ready = { ...operation, status: 'ready', unread: true, readUrl: '/mark' }
  const first = { ...center, items: [ready], active: 0, unread: 1, next: '/panel/operations?list=1&after=op1' }
  const requests: string[] = []
  const responses = [
    { ...center, items: [operation] }, first, { ...first, items: [], next: undefined },
    first, {}, { ...first, items: [{ ...ready, unread: false }], unread: 0 },
  ]
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    requests.push(init.method + ' ' + url)
    return Response.json(responses.shift())
  })
  const controller = createOperations(center, { ...center, items: [operation] })
  const stop = controller.start()
  t.mock.timers.tick(3000)
  await setImmediate()
  tab.hidden = true
  tab.dispatchEvent(new Event('visibilitychange'))
  t.mock.timers.tick(30000)
  assert.deepEqual(requests, ['GET /panel/operations?list=1'])
  tab.hidden = false
  tab.dispatchEvent(new Event('visibilitychange'))
  await setImmediate()
  assert.equal(controller.getState().page.unread, 1)
  t.mock.timers.tick(30000)
  assert.equal(requests.length, 2)
  controller.next()
  await setImmediate()
  assert.equal(controller.getState().previous, true)
  assert.equal(controller.getState().page.items.length, 0)
  assert.equal(requests[2], 'GET ' + first.next)
  controller.previous()
  await setImmediate()
  assert.equal(controller.getState().previous, false)
  await controller.markRead(controller.getState().page.items[0])
  assert.deepEqual(requests.slice(-2), ['POST /mark', 'GET /panel/operations?list=1'])
  assert.equal(controller.getState().page.unread, 0)
  stop()
  tab.dispatchEvent(new Event('visibilitychange'))
  assert.equal(requests.length, 6)
})

test('progress reports actual counts, unknown totals and safe error messages in both languages', () => {
  assert.equal(operationView({ ...operation, processed: 80 }, 'en').progress, 'Processed 80 rows')
  const view = operationView({ ...operation, title: 'Demo orders', titles: { ru: 'Заказы' },
    status: 'ready', total: 12, processed: 11, skipped: 1 }, 'ru')
  assert.equal(view.title, 'Экспорт · Заказы · CSV')
  assert.equal(view.status, 'Готово')
  assert.equal(view.progress, '11 из 12 · Пропущено 1')
  assert.equal(view.download, 'Скачать CSV')
  assert.equal(operationView({ ...operation, code: 'selection_empty' }, 'ru').reason, 'Нет доступных записей, обновите выбор.')
  assert.equal(operationView({ ...operation, code: 'untrusted detail' }, 'en').reason, undefined)
})

test('row progress cannot confirm an import and reconciliation never opens a stale report', () => {
  const applying: Operation = { ...operation, kind: 'import.apply', status: 'running', processed: 20,
    total: 20, reportUrl: '/obsolete' }
  const running = operationView({ ...applying, processed: 9 }, 'en')
  assert.equal(running.showProgressBar, true)
  assert.equal(running.status, 'Running')
  const finalizing = operationView(applying, 'en')
  assert.equal(finalizing.progress, '20 of 20')
  assert.equal(finalizing.showProgressBar, false)
  assert.equal(finalizing.status, 'Finalizing import')
  assert.equal(finalizing.canOpen, false)
  const checking = operationView({ ...applying, code: 'reconciling' }, 'ru')
  assert.equal(checking.status, 'Проверяем результат импорта')
  assert.equal(checking.tone, 'info')
  assert.equal(checking.reason, 'Статус обновится автоматически.')
  assert.equal(checking.showProgressBar, false)
  assert.equal(checking.canOpen, false)
  assert.equal(operationView({ ...applying, code: 'reconciling', processed: 0 }, 'en').progress, undefined)
  assert.equal(operationView({ ...applying, kind: 'export' }, 'en').status, 'Running')
})

test('a missing or expired import report preserves the committed outcome without exposing an action or deadline', () => {
  const report: Operation = { ...operation, kind: 'import.apply', status: 'ready',
    expiresAt: '2026-12-14T12:00:00Z', reportUrl: '/report' }
  assert.equal(operationView(report, 'en').canOpen, true)
  assert.equal(operationView(preview, 'en').canOpen, true)
  const lost = operationView({ ...report, code: 'applied_report_unavailable' }, 'en')
  const expired = operationView({ ...report, status: 'expired', code: 'applied_report_expired' }, 'ru')
  assert.equal(lost.status, 'Import applied')
  assert.equal(lost.reason, 'The report is unavailable.')
  assert.equal(expired.status, 'Импорт применён')
  assert.equal(expired.reason, 'Срок хранения отчёта истёк.')
  for (const row of [lost, expired]) {
    assert.equal(row.tone, 'success')
    assert.equal(row.canOpen, false)
    assert.ok(!row.expires)
  }
  // A code alone cannot turn an unrelated or unsuccessful operation into a successful import.
  assert.equal(operationView({ ...report, status: 'expired' }, 'en').status, 'Expired')
  assert.equal(operationView({ ...report, status: 'failed', code: 'applied_report_unavailable' }, 'en').status, 'Failed')
  assert.equal(operationView({ ...operation, status: 'expired', code: 'applied_report_expired' }, 'en').status, 'Expired')
})

test('background preview sends the file once per attempt, retries with the same key and discards it on success', async t => {
  const file = new File(['Name\nLamp'], 'products.CSV')
  let closed = false
  const controller = createImportPreview({ url: '/sync', queueUrl: '/queue', formats: ['csv'], queued: () => { closed = true } })
  const calls: { url: string, key: string, body: FormData }[] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    calls.push({ url, key: new Headers(init.headers).get('Idempotency-Key')!, body: init.body as FormData })
    return calls.length === 1 ? new Response(null, { status: 503 }) : accepted(preview)
  })
  await controller.select(file, true)
  assert.equal(closed, false)
  await controller.preview()
  assert.equal(closed, true)
  assert.equal(calls[0].key, calls[1].key)
  assert.ok(calls[0].key)
  assert.equal(calls[1].url, '/queue')
  assert.equal(calls[1].body.get('file'), file)
  assert.equal(calls[1].body.get('format'), 'csv')
  await controller.preview()
  assert.equal(calls.length, 2)
})

test('remapping invalidates queued approval and sends only the new mapping', async t => {
  const controller = createImportPreview(options, async () => true)
  const requests: [string, RequestInit][] = []
  t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
    requests.push([url, init])
    return init.method === 'GET' ? Response.json(data) : accepted(preview)
  })
  await controller.open()
  assert.equal(importView(controller.getState(), options, 'en').canApply, true)
  controller.assign('name', 2)
  assert.equal(importView(controller.getState(), options, 'en').canApply, false)
  await controller.apply()
  await controller.preview()
  assert.deepEqual(requests.map(([url]) => url), ['/review', '/remap'])
  assert.deepEqual(JSON.parse(requests[1][1].body as string), { mapping: { name: 2 } })
})

test('queued application requires server eligibility, a current preview and explicit user confirmation', async t => {
  let confirmed = false
  const requests: RequestInit[] = []
  const replies = [
    { ...data, canApply: false }, { ...data, confirmBefore: '2000-01-01T00:00:00Z' },
    { ...data, confirmation: 'unexpected' }, { ...data, invalid: 1 }, data,
  ]
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    if (init.method === 'GET') return Response.json(replies.shift())
    requests.push(init)
    return accepted({ ...operation, kind: 'import.apply' })
  })
  const controller = createImportPreview(options, async () => confirmed)
  for (let i = 0; i < 4; i++) {
    await controller.open()
    assert.equal(importView(controller.getState(), options, 'en').canApply, false)
    await controller.apply()
  }
  await controller.open()
  await controller.apply()
  assert.equal(requests.length, 0)
  confirmed = true
  await controller.apply()
  assert.equal(requests.length, 1)
  assert.deepEqual(JSON.parse(requests[0].body as string), { confirmed: true })
  assert.ok(new Headers(requests[0].headers).get('Idempotency-Key'))
})

test('queued report accepts a committed result and rejects malformed row totals', async t => {
  const report = { ...operation, kind: 'import.apply' as const, status: 'ready' as const, reportUrl: '/report' }
  const controller = createImportPreview({ url: report.reportUrl, operation: report, formats: [] })
  const data = { total: 1, created: 1, updated: 0, unchanged: 0, rows: [{ number: 2, status: 'created' }], errors: [] }
  let response = data
  t.mock.method(globalThis, 'fetch', async () => Response.json(response))
  await controller.open()
  assert.deepEqual(controller.getState().report, data)
  response = { ...data, total: 2 }
  await controller.open()
  assert.equal(controller.getState().report, undefined)
  assert.equal(controller.getState().error, 'Could not load the import report.')
})

test('a lost report requests a list refresh on close while a transient failure remains retryable', async t => {
  const report = { ...operation, kind: 'import.apply' as const, status: 'ready' as const, reportUrl: '/report' }
  let status = 503
  t.mock.method(globalThis, 'fetch', async () => Response.json({}, { status }))
  const refreshes: boolean[] = []
  for (status of [503, 410]) {
    const controller = createImportPreview({ url: report.reportUrl, operation: report, formats: [] })
    await controller.open()
    assert.equal(controller.getState().error, status === 410 ? 'The report is unavailable.' : 'Could not load the import report.')
    controller.close(refresh => refreshes.push(refresh))
    controller.dispose()
  }
  assert.deepEqual(refreshes, [false, true])
})

test('an open preview loses its apply action at the confirmation deadline and offers a new preview', async t => {
  const now = Date.now()
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now })
  const controller = createImportPreview(options, async () => true)
  const calls = t.mock.method(globalThis, 'fetch', async () => Response.json({
    ...data, confirmBefore: new Date(now + 2000).toISOString(),
  }))
  await controller.open()
  const view = () => importView(controller.getState(), options, 'en')
  assert.equal(view().canApply, true)
  assert.ok(view().confirmBefore)
  t.mock.timers.tick(2000)
  assert.equal(view().canApply, false)
  assert.equal(view().showPreview, true)
  await controller.apply()
  assert.equal(calls.mock.callCount(), 1)
})

test('an apply rejection arriving after the deadline lets the owner recheck the same file', async t => {
  const now = Date.now()
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now })
  const controller = createImportPreview(options, async () => true)
  const paths: string[] = []
  t.mock.method(globalThis, 'fetch', async (url: string) => {
    paths.push(url)
    if (url === '/review') return Response.json({ ...data, confirmBefore: new Date(now + 2000).toISOString() })
    if (url === '/apply') {
      t.mock.timers.tick(2000)
      return Response.json({ code: 'import_stale' }, { status: 409 })
    }
    return accepted(preview)
  })
  await controller.open()
  await controller.apply()
  const view = importView(controller.getState(), options, 'en')
  assert.equal(view.canApply, false)
  assert.equal(view.showPreview, true)
  assert.ok(!view.confirmBefore)
  await controller.apply()
  await controller.preview()
  assert.deepEqual(paths, ['/review', '/apply', '/remap'])
})

for (const timing of ['before', 'after']) {
  test(`a lost apply response ${timing} expiry preserves only the previously confirmed retry`, async t => {
    const now = Date.now()
    t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now })
    const requests: RequestInit[] = []
    let confirmations = 0
    const controller = createImportPreview(options, async () => { confirmations++; return true })
    t.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
      if (url === '/review') return Response.json({ ...data, confirmBefore: new Date(now + 2000).toISOString() })
      requests.push(init)
      if (requests.length === 1) {
        if (timing === 'after') t.mock.timers.tick(2000)
        throw new Error('lost acceptance')
      }
      return accepted({ ...operation, kind: 'import.apply' })
    })
    await controller.open()
    await controller.apply()
    if (timing === 'before') t.mock.timers.tick(2000)
    const state = controller.getState()
    const view = importView(state, options, 'en')
    assert.equal(state.retry, true)
    assert.equal(view.canApply, true)
    assert.equal(view.showPreview, false)
    assert.ok(!view.confirmBefore)
    controller.assign('name', 2)
    await controller.preview()
    assert.equal(requests.length, 1)
    await controller.apply()
    assert.equal(confirmations, 1)
    assert.equal(requests.length, 2)
    assert.deepEqual(requests[0].headers, requests[1].headers)
    assert.equal(requests[0].body, requests[1].body)
  })
}

test('a lost queue acceptance only retries the same confirmed apply action', async t => {
  let confirmations = 0
  const requests: RequestInit[] = []
  t.mock.method(globalThis, 'fetch', async (_url: string, init: RequestInit) => {
    if (init.method === 'GET') return Response.json(data)
    requests.push(init)
    if (requests.length === 1) throw new Error('lost acceptance')
    return accepted({ ...operation, kind: 'import.apply' })
  })
  const controller = createImportPreview(options, async () => { confirmations++; return true })
  await controller.open()
  await controller.apply()
  assert.equal(controller.getState().retry, true)
  controller.assign('name', 2)
  await controller.preview()
  assert.equal(requests.length, 1)
  await controller.apply()
  assert.equal(confirmations, 1)
  assert.equal(requests.length, 2)
  assert.deepEqual(requests[0].headers, requests[1].headers)
  assert.equal(requests[0].body, requests[1].body)
})

test('a terminal count cannot strand a queued row and an access refusal clears stale actions', async t => {
  const tab = Object.assign(new EventTarget(), { hidden: false, querySelector: () => null })
  Object.defineProperty(globalThis, 'document', { configurable: true, value: tab })
  t.after(() => Reflect.deleteProperty(globalThis, 'document'))
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const controller = createOperations(center, {
    ...center, active: 0, items: [operation, { ...operation, id: 'op2', status: 'ready', downloadUrl: '/download' }],
  })
  const requests = t.mock.method(globalThis, 'fetch', async () => new Response(null, { status: 403 }))
  const stop = controller.start()
  t.mock.timers.tick(3000)
  await setImmediate()
  assert.deepEqual(controller.getState().page.items, [])
  assert.equal(controller.getState().error, 'Access denied.')
  t.mock.timers.tick(3000)
  assert.equal(requests.mock.callCount(), 1)
  stop()
})

for (const scenario of ['temporary failure', 'clock skew', 'access revoked', 'persistent failure']) {
  test(`expiry refresh handles ${scenario} without polling idle results forever`, async t => {
    const tab = Object.assign(new EventTarget(), { hidden: false, querySelector: () => null })
    Object.defineProperty(globalThis, 'document', { configurable: true, value: tab })
    const now = Date.UTC(2026, 11, 13, 12)
    t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now })
    const skew = scenario === 'clock skew'
    const expires = now + (skew ? -60000 : 2000)
    const ready = { ...operation, status: 'ready' as const, expiresAt: new Date(expires).toISOString(), downloadUrl: '/download' }
    const page = { ...center, active: 0, items: [ready] }
    let calls = 0
    t.mock.method(globalThis, 'fetch', async () => {
      calls++
      if (scenario === 'access revoked') return new Response(null, { status: 403 })
      if (skew && calls === 1) return Response.json(page, { headers: { Date: new Date(expires - 60000).toUTCString() } })
      if (scenario === 'persistent failure' || calls === 1) return new Response(null, { status: 503 })
      return Response.json({ ...page, items: [{ ...ready, status: 'expired', downloadUrl: undefined }] })
    })
    const controller = createOperations(center, page)
    const stop = controller.start()
    t.after(() => { stop(); Reflect.deleteProperty(globalThis, 'document') })
    async function tick(delay: number) {
      t.mock.timers.tick(delay)
      await setImmediate()
    }
    await tick(2600)
    assert.equal(calls, 1)
    await tick(9000)
    if (skew) {
      assert.equal(calls, 1)
      await tick(52000)
    }
    if (scenario === 'access revoked') {
      assert.deepEqual(controller.getState().page.items, [])
    } else if (scenario === 'persistent failure') {
      for (let i = 0; i < 5; i++) await tick(60000)
      assert.ok(calls > 1 && calls <= 4)
    } else {
      assert.equal(calls, 2)
      assert.equal(controller.getState().page.items[0].status, 'expired')
      assert.equal(controller.getState().page.items[0].downloadUrl, undefined)
      assert.equal(controller.getState().error, undefined)
    }
    const final = calls
    await tick(120000)
    assert.equal(calls, final)
  })
}
