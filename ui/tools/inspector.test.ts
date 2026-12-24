import assert from 'node:assert/strict'
import test from 'node:test'
import { inspectionView, resourceInspection, type Inspection } from '../src/shared/inspector.ts'
import { ensureLocale, translate } from '../src/shared/locale.ts'

test('the shared inspector distinguishes observed, absent and uncertain COUNT', async () => {
  await ensureLocale('ru')
  const report: Inspection = {
    preparationMs: 1, header: true, footer: true,
    tables: [{ counted: true }, { counted: false }, { counted: false, countUnknown: true }].map((flags, i) => ({
      key: String(i), header: true, footer: true, sql: { count: 1, elapsedMs: 1, ...flags },
    })),
  }
  const labels = (language: string) => inspectionView(report, 'footer', language,
    (message, parameters) => translate(language, message, parameters)).tables.map(table => table.counted)
  assert.deepEqual(labels('en'), ['With COUNT', 'Without COUNT', 'COUNT unknown'])
  assert.deepEqual(labels('ru'), ['С COUNT', 'Без COUNT', 'Наличие COUNT неизвестно'])
})

const selection = (report?: Inspection, language = 'en') => resourceInspection(report, 'orders', language,
  (message, parameters) => translate(language, message, parameters))
const both = { header: true, footer: true }
const orders = { ...both, key: 'orders' }
const sql = { dialect: 'postgres', elapsedMs: 0.5, count: 2, counted: true }
const page = { ...both, preparationMs: 1.25 }

test('compact placement keeps ambiguous and incompatible reports in the shell', () => {
  assert.equal(selection(), undefined)
  for (const tables of [[], [orders, orders], [{ ...orders, key: 'other' }], [{ ...orders, footer: false }]]) {
    assert.equal(selection({ ...page, tables }), undefined)
  }
  // Header-only SQL needs the original layout so its details remain available.
  assert.equal(selection({ ...page, footer: false, tables: [{ ...orders, sql, footer: false }] }), undefined)
  assert.equal(selection({ ...page, header: false, tables: [{ ...orders, header: false }] }), undefined)
})

test('compact placement separates page preparation, SQL timings and authorized details', async () => {
  await ensureLocale('ru')
  const basic = selection({ ...page, footer: false, tables: [{ ...orders, footer: false }] })
  assert.equal(basic?.header, true)
  assert.equal(basic?.preparation, '1.25 ms')
  assert.equal(basic?.footer, false)
  assert.equal(basic?.table.engine, undefined)

  const summary = selection({ ...page, header: false, tables: [{ ...orders, header: false, sql }] })
  assert.equal(summary?.header, false)
  assert.equal(summary?.footer, true)
  assert.equal(summary?.table.engine, 'PostgreSQL')
  assert.equal(summary?.table.total, '0.5 ms')
  assert.equal(summary?.table.queries, undefined)

  const queries = [{ pattern: 'SELECT … FROM _', elapsedMs: 0.4, slow: true }]
  const debug = selection({ ...page, tables: [{ ...orders, sql: { ...sql, dialect: 'sqlite', queries, countUnknown: true } }] }, 'ru')
  assert.equal(debug?.header, true)
  assert.equal(debug?.footer, true)
  assert.equal(debug?.table.engine, 'SQLite')
  assert.equal(debug?.table.counted, 'Наличие COUNT неизвестно')
  assert.equal(debug?.table.queries?.[0].slow, true)
  assert.equal(debug?.table.queries?.[0].pattern, queries[0].pattern)
})
