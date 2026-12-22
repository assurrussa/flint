import { useMemo, useState } from 'react'
import {
  computeChartGeometry, defaultChartValueFormat, type ChartProps,
} from '../shared/chart.ts'
import '../shared/chart.css'

export function Chart({
  type = 'line',
  series,
  title,
  yLabel,
  height = 220,
  showLegend = true,
  showGrid = true,
  periods,
  activePeriod,
  onPeriodChange,
  formatValue = defaultChartValueFormat,
  emptyLabel = 'No data yet.',
}: ChartProps) {
  const [hidden, setHidden] = useState<string[]>([])
  const [activeIndex, setActiveIndex] = useState<number | null>(null)
  const hiddenSet = useMemo(() => new Set(hidden), [hidden])
  const geo = useMemo(
    () => computeChartGeometry(series, hiddenSet, { height, formatValue }),
    [series, hiddenSet, height, formatValue],
  )
  const visibleSeries = useMemo(() => geo.series.filter(s => !s.hidden), [geo.series])

  function toggleSeries(key: string) {
    setHidden(prev => prev.includes(key) ? prev.filter(k => k !== key) : [...prev, key])
  }

  const hasData = geo.categories.length > 0 && series.length > 0
  const activeCategory = activeIndex !== null ? geo.categories[activeIndex] : undefined

  return (
    <div className="flint-chart" data-chart-type={type}>
      {(title || (periods && periods.length > 0)) && (
        <div className="flint-chart-header">
          {title && <h3 className="flint-chart-title">{title}</h3>}
          {periods && periods.length > 0 && (
            <div className="flint-chart-periods" role="group" aria-label={title ?? 'Period'}>
              {periods.map(period => (
                <button key={period.value} type="button" className="flint-chart-period"
                  aria-pressed={activePeriod === period.value}
                  onClick={() => onPeriodChange?.(period.value)}>
                  {period.label}
                </button>
              ))}
            </div>
          )}
        </div>
      )}

      {!hasData ? (
        <p className="flint-chart-empty">{emptyLabel}</p>
      ) : type === 'donut' ? (
        <div className="flint-chart-donut-wrap">
          <svg className="flint-chart-donut-svg" viewBox="0 0 200 200" role="img" aria-label={title ?? 'Donut chart'}>
            {geo.donutSlices.map((slice, idx) => (
              <path key={slice.key} d={slice.path} fill={slice.color} tabIndex={0} className="flint-chart-bar"
                aria-label={`${slice.label}: ${formatValue(slice.value)} (${slice.percentage}%)`}
                onMouseEnter={() => setActiveIndex(idx)} onFocus={() => setActiveIndex(idx)}
                onMouseLeave={() => setActiveIndex(null)} onBlur={() => setActiveIndex(null)} />
            ))}
            <text x="100" y="96" textAnchor="middle" className="flint-chart-donut-total">{formatValue(geo.donutTotal)}</text>
            <text x="100" y="114" textAnchor="middle" className="flint-chart-donut-sub">
              {activeIndex !== null && geo.donutSlices[activeIndex]
                ? `${geo.donutSlices[activeIndex]!.percentage}%`
                : 'Total'}
            </text>
          </svg>
          {showLegend && (
            <div className="flint-chart-legend">
              {geo.donutSlices.map(slice => (
                <span key={slice.key} className="flint-chart-tooltip-item">
                  <span className="flint-chart-swatch" style={{ background: slice.color }} />
                  <span>{slice.label}</span>
                  <strong>{formatValue(slice.value)}</strong>
                </span>
              ))}
            </div>
          )}
        </div>
      ) : (
        <div className="flint-chart-stage" onMouseLeave={() => setActiveIndex(null)}>
          <svg className="flint-chart-svg" viewBox={`0 0 ${geo.width} ${geo.height}`} role="img" aria-label={title ?? 'Chart'}>
            {yLabel && <text x={geo.plotLeft} y={10} className="flint-chart-axis-label">{yLabel}</text>}
            {geo.ticks.map(tick => (
              <g key={tick.y}>
                {showGrid && (
                  <line x1={geo.plotLeft} y1={tick.y} x2={geo.plotLeft + geo.plotWidth} y2={tick.y} className="flint-chart-gridline" />
                )}
                <text x={geo.plotLeft - 8} y={tick.y + 4} textAnchor="end" className="flint-chart-axis-label">{tick.label}</text>
              </g>
            ))}

            {type === 'bar' ? (
              geo.categories.map((cat, catIdx) => {
                const groupWidth = geo.plotWidth / Math.max(1, geo.categories.length)
                const innerPad = Math.min(8, groupWidth * 0.14)
                const usable = Math.max(6, groupWidth - innerPad * 2)
                const barWidth = Math.max(4, usable / Math.max(1, visibleSeries.length) - 2)
                const baselineY = geo.plotTop + geo.plotHeight
                return (
                  <g key={cat}>
                    {visibleSeries.map((s, sIdx) => {
                      const pt = s.points[catIdx]
                      if (!pt) return null
                      const x = geo.plotLeft + catIdx * groupWidth + innerPad + sIdx * (barWidth + 2)
                      const barHeight = Math.max(1, baselineY - pt.y)
                      return (
                        <rect key={s.key} x={x} y={pt.y} width={barWidth} height={barHeight} rx={3}
                          fill={s.color} tabIndex={0} className="flint-chart-bar"
                          aria-label={`${s.label} ${cat}: ${formatValue(pt.value)}`}
                          onMouseEnter={() => setActiveIndex(catIdx)} onFocus={() => setActiveIndex(catIdx)} />
                      )
                    })}
                    <text x={geo.plotLeft + catIdx * groupWidth + groupWidth / 2} y={geo.height - 10}
                      textAnchor="middle" className="flint-chart-axis-label">{cat}</text>
                  </g>
                )
              })
            ) : (
              <>
                {visibleSeries.map(s => (
                  <g key={s.key}>
                    {type === 'area' && s.areaPath && <path d={s.areaPath} fill={s.color} opacity={0.14} />}
                    <polyline points={s.polyline} fill="none" stroke={s.color} strokeWidth={2.25}
                      strokeLinecap="round" strokeLinejoin="round" />
                    {s.points.map((pt, idx) => (
                      <circle key={pt.label} cx={pt.x} cy={pt.y} r={activeIndex === idx ? 5 : 3.25}
                        fill={s.color} tabIndex={0} className="flint-chart-point"
                        aria-label={`${s.label} ${pt.label}: ${formatValue(pt.value)}`}
                        onMouseEnter={() => setActiveIndex(idx)} onFocus={() => setActiveIndex(idx)} />
                    ))}
                  </g>
                ))}
                {geo.categories.map((cat, idx) => {
                  const pt = geo.series[0]?.points[idx]
                  if (!pt) return null
                  return (
                    <text key={cat} x={pt.x} y={geo.height - 10} textAnchor="middle" className="flint-chart-axis-label">{cat}</text>
                  )
                })}
              </>
            )}
          </svg>

          {activeCategory !== undefined && activeIndex !== null && (
            <div className="flint-chart-tooltip" role="status" aria-live="polite">
              <strong>{activeCategory}</strong>
              {visibleSeries.map(s => {
                const pt = s.points[activeIndex]
                if (!pt) return null
                return (
                  <span key={s.key} className="flint-chart-tooltip-item">
                    <span className="flint-chart-swatch" style={{ background: s.color }} />
                    <span>{s.label}:</span>
                    <strong>{formatValue(pt.value)}</strong>
                  </span>
                )
              })}
            </div>
          )}
        </div>
      )}

      {hasData && showLegend && type !== 'donut' && geo.series.length > 0 && (
        <div className="flint-chart-legend">
          {geo.series.map(s => (
            <button key={s.key} type="button" className="flint-chart-legend-item"
              aria-pressed={!s.hidden} onClick={() => toggleSeries(s.key)}>
              <span className="flint-chart-swatch" style={{ background: s.color }} />
              <span>{s.label}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
