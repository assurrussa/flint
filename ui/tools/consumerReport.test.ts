import assert from 'node:assert/strict'
import test from 'node:test'
import { dailyVisits, type Metrics } from '../../examples/starter/web/testdata/consumer/pages/reports.ts'

test('the analytics example exposes exact daily values even when all bars are empty', () => {
  const report: Metrics = { daily: [3, 0, 1], period: 'week', total: 4, peak: 3, sources: [] }
  const days = dailyVisits(report)
  assert.equal(days[0].height, '100%')
  assert.deepEqual(days.map(item => item.label), ['3 days ago · 3 visits', '2 days ago · 0 visits', 'Yesterday · 1 visit'])
  assert.equal(dailyVisits({ ...report, daily: [0], peak: 0 })[0].height, '0%')
  assert.deepEqual(dailyVisits({ ...report, daily: [] }), [])
})
