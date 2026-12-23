import assert from 'node:assert/strict'
import test from 'node:test'
import { computeBarRects, computeChartGeometry, defaultChartValueFormat, type ChartSeries } from '../src/shared/chart.ts'

const sample: ChartSeries[] = [
  {
    key: 'orders',
    label: 'Orders',
    tone: 'accent',
    points: [
      { label: 'Mon', value: 10 },
      { label: 'Tue', value: 25 },
      { label: 'Wed', value: 40 },
    ],
  },
  {
    key: 'refunds',
    label: 'Refunds',
    tone: 'danger',
    points: [
      { label: 'Mon', value: 2 },
      { label: 'Tue', value: 5 },
      { label: 'Wed', value: 3 },
    ],
  },
]

test('computeChartGeometry computes categories, nice bounds, polylines, areas, and donut slices', () => {
  const geo = computeChartGeometry(sample, new Set())
  assert.deepEqual(geo.categories, ['Mon', 'Tue', 'Wed'])
  assert.equal(geo.min, 0)
  assert.equal(geo.max, 50)
  assert.equal(geo.ticks.length, 5)
  assert.equal(geo.series.length, 2)
  assert.ok(geo.series[0]!.polyline.split(' ').length === 3)
  assert.ok(geo.series[0]!.areaPath.startsWith('M ') && geo.series[0]!.areaPath.endsWith(' Z'))
  assert.equal(geo.donutSlices.length, 2)
  assert.equal(geo.donutTotal, 85)
})

test('computeChartGeometry rescales when a series is toggled off', () => {
  const geo = computeChartGeometry(sample, new Set(['orders']))
  assert.equal(geo.series[0]!.hidden, true)
  assert.equal(geo.series[1]!.hidden, false)
  assert.equal(geo.max, 5)
  // Single visible series produces per-point donut slices.
  assert.equal(geo.donutSlices.length, 3)
  assert.equal(geo.donutTotal, 10)
})

test('computeChartGeometry handles negative values and empty data safely', () => {
  const neg = computeChartGeometry([{ key: 'net', label: 'Net', points: [{ label: 'Q1', value: -15 }, { label: 'Q2', value: 18 }] }], new Set())
  assert.equal(neg.min, -20)
  assert.equal(neg.max, 20)
  const { bars: negBars } = computeBarRects(neg, neg.series, false)
  assert.equal(negBars.length, 2)
  assert.ok(negBars[0]!.y >= neg.baselineY - 0.01 && negBars[0]!.height > 0, 'negative bar extends below baseline')
  assert.ok(negBars[1]!.y < neg.baselineY && negBars[1]!.height > 0, 'positive bar extends above baseline')

  const stackedGeo = computeChartGeometry(sample, new Set(), { stacked: true })
  assert.equal(stackedGeo.max, 50)
  const { bars: stackedBars } = computeBarRects(stackedGeo, stackedGeo.series, true)
  assert.equal(stackedBars.length, 6)

  const empty = computeChartGeometry([], new Set())
  assert.deepEqual(empty.categories, [])
  assert.deepEqual(empty.donutSlices, [])
  assert.equal(empty.donutTotal, 0)
})

test('defaultChartValueFormat formats integers, decimals, thousands, and millions', () => {
  assert.equal(defaultChartValueFormat(0), '0')
  assert.equal(defaultChartValueFormat(42), '42')
  assert.equal(defaultChartValueFormat(12.5), '12.5')
  assert.equal(defaultChartValueFormat(15000), '15k')
  assert.equal(defaultChartValueFormat(2_500_000), '2.5M')
  assert.equal(defaultChartValueFormat(Number.NaN), '0')
})
