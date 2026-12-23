export type ChartType = 'line' | 'area' | 'bar' | 'donut'

export type ChartTone = 'accent' | 'info' | 'success' | 'warning' | 'danger' | 'neutral'

export interface ChartPoint {
  label: string
  value: number
  detail?: string
}

export interface ChartSeries {
  key: string
  label: string
  tone?: ChartTone | (string & {})
  points: readonly ChartPoint[]
}

export interface ChartPeriodOption {
  value: string
  label: string
}

export interface ChartProps {
  type?: ChartType
  series: readonly ChartSeries[]
  title?: string
  yLabel?: string
  height?: number
  stacked?: boolean
  showLegend?: boolean
  showGrid?: boolean
  periods?: readonly ChartPeriodOption[]
  activePeriod?: string
  onPeriodChange?: (period: string) => void
  formatValue?: (value: number) => string
  emptyLabel?: string
}

export interface ChartTick {
  value: number
  label: string
  y: number
}

export interface ChartComputedPoint {
  x: number
  y: number
  value: number
  label: string
  detail?: string
}

export interface ChartComputedSeries {
  key: string
  label: string
  color: string
  hidden: boolean
  points: ChartComputedPoint[]
  polyline: string
  areaPath: string
}

export interface DonutSlice {
  key: string
  label: string
  value: number
  percentage: number
  color: string
  path: string
}

export interface ChartGeometry {
  width: number
  height: number
  plotLeft: number
  plotTop: number
  plotWidth: number
  plotHeight: number
  categories: string[]
  min: number
  max: number
  baselineY: number
  ticks: ChartTick[]
  series: ChartComputedSeries[]
  donutSlices: DonutSlice[]
  donutTotal: number
}

const CHART_COLORS = [
  'var(--flint-chart-1, var(--flint-accent, #1d56b5))',
  'var(--flint-chart-2, #0d9488)',
  'var(--flint-chart-3, #d97706)',
  'var(--flint-chart-4, #7c3aed)',
  'var(--flint-chart-5, #e11d48)',
  'var(--flint-chart-6, #475569)',
]

const TONE_COLORS: Record<string, string> = {
  accent: 'var(--flint-accent, #1d56b5)',
  info: 'var(--flint-info, #0284c7)',
  success: 'var(--flint-success, #15803d)',
  warning: 'var(--flint-warning, #b45309)',
  danger: 'var(--flint-danger, #b91c1c)',
  neutral: 'var(--flint-muted, #64748b)',
}

export function chartSeriesColor(series: ChartSeries, index: number): string {
  if (series.tone && Object.hasOwn(TONE_COLORS, series.tone)) return TONE_COLORS[series.tone]!
  return CHART_COLORS[index % CHART_COLORS.length]!
}

export function defaultChartValueFormat(value: number): string {
  if (!Number.isFinite(value)) return '0'
  if (Math.abs(value) >= 1_000_000) return `${(value / 1_000_000).toFixed(1).replace(/\.0$/, '')}M`
  if (Math.abs(value) >= 10_000) return `${(value / 1_000).toFixed(1).replace(/\.0$/, '')}k`
  return Number.isInteger(value) ? String(value) : value.toFixed(2).replace(/\.?0+$/, '')
}

function niceUpperBound(maxVal: number): number {
  if (maxVal <= 0) return 1
  const exp = Math.floor(Math.log10(maxVal))
  const mag = 10 ** exp
  const norm = maxVal / mag
  const step = norm <= 1 ? 1 : norm <= 2 ? 2 : norm <= 5 ? 5 : 10
  return step * mag
}

export interface ChartBarRect {
  key: string
  seriesLabel: string
  category: string
  catIdx: number
  value: number
  color: string
  x: number
  y: number
  width: number
  height: number
}

export function computeBarRects(
  geo: ChartGeometry,
  visibleSeries: readonly ChartComputedSeries[],
  stacked = false,
): { bars: ChartBarRect[]; labelCenters: number[] } {
  const groupWidth = geo.plotWidth / Math.max(1, geo.categories.length)
  const innerPad = Math.min(8, groupWidth * 0.14)
  const usable = Math.max(6, groupWidth - innerPad * 2)
  const span = geo.max - geo.min || 1
  const yForValue = (val: number) => geo.plotTop + ((geo.max - val) / span) * geo.plotHeight
  const bars: ChartBarRect[] = []
  const labelCenters: number[] = []
  for (let catIdx = 0; catIdx < geo.categories.length; catIdx++) {
    const cat = geo.categories[catIdx]!
    labelCenters.push(geo.plotLeft + catIdx * groupWidth + groupWidth / 2)
    if (stacked) {
      let posAcc = 0
      let negAcc = 0
      const barWidth = Math.max(6, usable)
      const x = geo.plotLeft + catIdx * groupWidth + innerPad
      for (const s of visibleSeries) {
        const pt = s.points[catIdx]
        if (!pt) continue
        const from = pt.value >= 0 ? posAcc : negAcc
        const to = from + pt.value
        if (pt.value >= 0) posAcc = to
        else negAcc = to
        const y1 = yForValue(from)
        const y2 = yForValue(to)
        const top = Math.min(y1, y2)
        const height = Math.max(1, Math.abs(y2 - y1))
        bars.push({ key: `${cat}:${s.key}`, seriesLabel: s.label, category: cat, catIdx, value: pt.value, color: s.color, x, y: +top.toFixed(2), width: +barWidth.toFixed(2), height: +height.toFixed(2) })
      }
    } else {
      const barWidth = Math.max(4, usable / Math.max(1, visibleSeries.length) - 2)
      visibleSeries.forEach((s, sIdx) => {
        const pt = s.points[catIdx]
        if (!pt) return
        const x = geo.plotLeft + catIdx * groupWidth + innerPad + sIdx * (barWidth + 2)
        const top = Math.min(geo.baselineY, pt.y)
        const height = Math.max(1, Math.abs(geo.baselineY - pt.y))
        bars.push({ key: `${cat}:${s.key}`, seriesLabel: s.label, category: cat, catIdx, value: pt.value, color: s.color, x: +x.toFixed(2), y: +top.toFixed(2), width: +barWidth.toFixed(2), height: +height.toFixed(2) })
      })
    }
  }
  return { bars, labelCenters }
}

export function computeChartGeometry(
  seriesList: readonly ChartSeries[],
  hiddenKeys: ReadonlySet<string>,
  options: { width?: number; height?: number; stacked?: boolean; formatValue?: (v: number) => string } = {},
): ChartGeometry {
  const width = options.width ?? 560
  const height = options.height ?? 220
  const plotLeft = 48
  const plotRight = 16
  const plotTop = 16
  const plotBottom = 32
  const plotWidth = Math.max(120, width - plotLeft - plotRight)
  const plotHeight = Math.max(80, height - plotTop - plotBottom)
  const fmt = options.formatValue ?? defaultChartValueFormat

  const categories: string[] = []
  for (const s of seriesList) {
    for (const pt of s.points) {
      if (!categories.includes(pt.label)) categories.push(pt.label)
    }
  }

  let rawMax = 0
  let rawMin = 0
  if (options.stacked) {
    const posSums = new Map<string, number>()
    const negSums = new Map<string, number>()
    for (const s of seriesList) {
      if (hiddenKeys.has(s.key)) continue
      for (const pt of s.points) {
        if (pt.value >= 0) posSums.set(pt.label, (posSums.get(pt.label) ?? 0) + pt.value)
        else negSums.set(pt.label, (negSums.get(pt.label) ?? 0) + pt.value)
      }
    }
    for (const v of posSums.values()) if (v > rawMax) rawMax = v
    for (const v of negSums.values()) if (v < rawMin) rawMin = v
  } else {
    for (const s of seriesList) {
      if (hiddenKeys.has(s.key)) continue
      for (const pt of s.points) {
        if (pt.value > rawMax) rawMax = pt.value
        if (pt.value < rawMin) rawMin = pt.value
      }
    }
  }
  const min = rawMin < 0 ? -niceUpperBound(-rawMin) : 0
  const max = niceUpperBound(rawMax)
  const span = max - min || 1

  const tickCount = 4
  const ticks: ChartTick[] = []
  for (let i = 0; i <= tickCount; i++) {
    const ratio = i / tickCount
    const value = min + span * (1 - ratio)
    ticks.push({
      value,
      label: fmt(value),
      y: +(plotTop + ratio * plotHeight).toFixed(2),
    })
  }

  const count = Math.max(1, categories.length)
  const xForIndex = (idx: number) => {
    if (count === 1) return plotLeft + plotWidth / 2
    return plotLeft + (idx / (count - 1)) * plotWidth
  }
  const yForValue = (val: number) => plotTop + ((max - val) / span) * plotHeight
  const baselineY = yForValue(Math.max(min, 0))

  const series: ChartComputedSeries[] = seriesList.map((s, idx) => {
    const color = chartSeriesColor(s, idx)
    const hidden = hiddenKeys.has(s.key)
    const byLabel = new Map(s.points.map(p => [p.label, p]))
    const points: ChartComputedPoint[] = categories.map((cat, catIdx) => {
      const pt = byLabel.get(cat)
      const val = pt?.value ?? 0
      return {
        x: +xForIndex(catIdx).toFixed(2),
        y: +yForValue(val).toFixed(2),
        value: val,
        label: cat,
        detail: pt?.detail,
      }
    })
    const polyline = points.map(p => `${p.x},${p.y}`).join(' ')
    const areaPath = points.length
      ? `M ${points[0]!.x},${baselineY.toFixed(2)} ` +
        points.map(p => `L ${p.x},${p.y}`).join(' ') +
        ` L ${points[points.length - 1]!.x},${baselineY.toFixed(2)} Z`
      : ''
    return { key: s.key, label: s.label, color, hidden, points, polyline, areaPath }
  })

  // Donut computation uses first visible series (or totals per series if single-point each).
  const visible = series.filter(s => !s.hidden)
  const donutSource: Array<{ key: string; label: string; value: number; color: string }> =
    visible.length === 1
      ? visible[0]!.points.map((pt, i) => ({
          key: `${visible[0]!.key}:${pt.label}`,
          label: pt.label,
          value: Math.max(0, pt.value),
          color: CHART_COLORS[i % CHART_COLORS.length]!,
        }))
      : visible.map(s => ({
          key: s.key,
          label: s.label,
          value: Math.max(0, s.points.reduce((sum, p) => sum + p.value, 0)),
          color: s.color,
        }))

  const donutTotal = donutSource.reduce((sum, d) => sum + d.value, 0)
  const cx = 100
  const cy = 100
  const rOuter = 82
  const rInner = 50
  let angle = -Math.PI / 2
  const donutSlices: DonutSlice[] = donutTotal > 0
    ? donutSource.filter(d => d.value > 0).map(d => {
        const frac = d.value / donutTotal
        const sweep = frac >= 0.9999 ? Math.PI * 1.9999 : frac * Math.PI * 2
        const start = angle
        const end = angle + sweep
        angle = end
        const large = sweep > Math.PI ? 1 : 0
        const x1 = cx + rOuter * Math.cos(start)
        const y1 = cy + rOuter * Math.sin(start)
        const x2 = cx + rOuter * Math.cos(end)
        const y2 = cy + rOuter * Math.sin(end)
        const x3 = cx + rInner * Math.cos(end)
        const y3 = cy + rInner * Math.sin(end)
        const x4 = cx + rInner * Math.cos(start)
        const y4 = cy + rInner * Math.sin(start)
        const path = [
          `M ${x1.toFixed(2)} ${y1.toFixed(2)}`,
          `A ${rOuter} ${rOuter} 0 ${large} 1 ${x2.toFixed(2)} ${y2.toFixed(2)}`,
          `L ${x3.toFixed(2)} ${y3.toFixed(2)}`,
          `A ${rInner} ${rInner} 0 ${large} 0 ${x4.toFixed(2)} ${y4.toFixed(2)}`,
          'Z',
        ].join(' ')
        return {
          key: d.key,
          label: d.label,
          value: d.value,
          percentage: Math.round(frac * 1000) / 10,
          color: d.color,
          path,
        }
      })
    : []

  return {
    width,
    height,
    plotLeft,
    plotTop,
    plotWidth,
    plotHeight,
    categories,
    min,
    max,
    baselineY: +baselineY.toFixed(2),
    ticks,
    series,
    donutSlices,
    donutTotal,
  }
}
