import assert from 'node:assert/strict'
import test from 'node:test'
import { inspectionView, type Inspection } from '../src/shared/inspector.ts'
import { translate } from '../src/shared/locale.ts'

test('the shared inspector distinguishes observed, absent and uncertain COUNT', () => {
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
