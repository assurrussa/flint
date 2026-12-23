import { Link } from '@inertiajs/react'
import { useLayoutEffect, useRef, useState, type ComponentType, type CSSProperties } from 'react'
import registry from 'virtual:flint-slots'
import type { ShellProps } from '../shared/contracts.ts'
import {
  arrange, dashboardCards, dashboardLayout, dashboardSnapshot, defaultLayout, focusMovedWidget, focusWidgetResult,
  handleEditorKey, metricIcon, moveWidget, receiveDashboard, resizeWidget, saveDashboardLayout, selectedWidth,
  showWidget, widgetEmptyText, widgetPosition, widgetWidths, type CustomWidgetProps, type Layout, type Widget,
} from '../shared/dashboard.ts'
import { localized, localizedError, localizedTitle } from '../shared/locale.ts'
import { workspaceErrorCode } from '../shared/workspace.ts'
import { useLocale } from './locale.ts'
import { Chart } from './Chart.tsx'
import { Icon } from './Icon.tsx'
import { Badge } from './uiPrimitives.tsx'
import '../shared/dashboard.css'

const customWidgets = registry as Record<string, ComponentType<CustomWidgetProps> | undefined>

export function DashboardWidgets({ widgets, shell }: { widgets: Widget[], shell: ShellProps }) {
  const { language, t } = useLocale()
  const [page] = useState(() => dashboardSnapshot(shell))
  const [layout, renderLayout] = useState(() => dashboardLayout(page, widgets))
  // Save can run before React commits the last edit.
  const draft = useRef(layout)
  function setLayout(next: Layout) {
    draft.current = next
    renderLayout(next)
  }
  useLayoutEffect(() => receiveDashboard(page), [page])
  const [busy, setBusy] = useState(false)
  // A second activation can arrive before React commits the disabled controls.
  const saving = useRef(false)
  const [error, setError] = useState('')
  const editor = useRef<HTMLDetailsElement>(null)
  const moved = useRef<HTMLButtonElement>(null)
  const [movedKey, setMovedKey] = useState('')
  const widths = shell.workspace?.dashboardWidths
  const [showWidths, setShowWidths] = useState(false)
  const arranged = arrange(widgets, layout)
  const cards = dashboardCards(arranged, layout, language)
  const title = (widget: Widget) => localizedTitle(language, widget)
  useLayoutEffect(() => {
    if (moved.current) focusMovedWidget(moved.current)
    moved.current = null
  }, [layout])
  useLayoutEffect(() => {
    if (error) focusWidgetResult(editor.current, '[role="alert"]')
  }, [error])
  function move(button: HTMLButtonElement, key: string, delta: -1 | 1) {
    if (saving.current) return
    const next = moveWidget(draft.current, key, delta)
    if (next === draft.current) return
    moved.current = button
    setLayout(next)
    setMovedKey(key)
  }
  function reset() {
    if (saving.current) return
    setMovedKey('')
    setLayout(defaultLayout(widgets))
  }
  // Restore before closing. Rapid reopen can coalesce the native toggle events.
  function restoreOnClose() {
    setMovedKey('')
    setShowWidths(false)
    if (!widths || !editor.current?.open) return
    setLayout(dashboardLayout(page, widgets))
    setError('')
  }
  function close() {
    restoreOnClose()
    if (editor.current) editor.current.open = false
    focusWidgetResult(editor.current, 'summary')
  }
  async function save() {
    if (saving.current) return
    saving.current = true
    setBusy(true)
    setError('')
    try {
      await saveDashboardLayout(page, widgets, draft.current)
      close()
    } catch (err) { setError(workspaceErrorCode(err)) }
    finally {
      saving.current = false
      setBusy(false)
    }
  }
  return <>
    {shell.workspace?.url && <details className="flint-widget-editor" ref={editor} data-widths={widths} data-show-widths={showWidths}
      onKeyDown={event => handleEditorKey(event, saving.current, close)}>
      <summary className="flint-button flint-button-secondary" title={t('Arrange widgets')} aria-disabled={busy}
        onClick={event => saving.current ? event.preventDefault() : restoreOnClose()}>
        <Icon name="grid" /><span>{t('Arrange widgets')}</span>
      </summary>
      {widths && <>
        <button type="button" className="flint-widget-width-toggle flint-button flint-button-secondary"
          aria-expanded={showWidths} disabled={busy} onClick={() => setShowWidths(value => !value)}>
          {t('Desktop widths')}<Icon name="chevron" />
        </button>
        <p className="flint-widget-hint">{t('Widths apply on wide screens.')}</p>
      </>}
      <div className="flint-widget-rows">
        {arranged.map((widget, index) => <div key={widget.key} className="flint-widget-row">
          <label><input type="checkbox" checked={!layout.hidden.includes(widget.key)} disabled={busy}
            onChange={() => { if (!saving.current) setLayout(showWidget(draft.current, widget.key)) }} /> {title(widget)}</label>
          {widths && <select aria-label={t('Width') + ' · ' + title(widget)} disabled={busy}
            value={selectedWidth(layout, widget.key) ?? ''}
            onChange={event => { if (!saving.current) setLayout(resizeWidget(draft.current, widget.key, event.currentTarget.value)) }}>
            <option value="">{t('Auto ({span}/12)', { span: widget.span })}</option>
            {widgetWidths.map(span => <option key={span} value={span}>{span} / 12</option>)}
          </select>}
          <button type="button" className="flint-icon-button" disabled={busy || index === 0}
            aria-label={t('Move up') + ' · ' + title(widget)} onClick={event => move(event.currentTarget, widget.key, -1)}>↑</button>
          <button type="button" className="flint-icon-button" disabled={busy || index + 1 === arranged.length}
            aria-label={t('Move down') + ' · ' + title(widget)} onClick={event => move(event.currentTarget, widget.key, 1)}>↓</button>
        </div>)}
      </div>
      <span className="flint-sr-only" role="status">{widgetPosition(arranged, movedKey, language)}</span>
      {error && <p role="alert" tabIndex={-1}>{localizedError(language, '', error)}</p>}
      <div className="flint-widget-controls">
        <button type="button" disabled={busy} className="flint-button flint-button-secondary"
          onClick={reset}>{t('Reset widgets')}</button>
        {widths && <button type="button" disabled={busy} className="flint-button flint-button-secondary"
          onClick={() => { if (!saving.current) close() }}>{t('Cancel')}</button>}
        <button type="button" disabled={busy} className="flint-button" onClick={save}>{t('Save')}</button>
      </div>
    </details>}
    <div className="flint-widgets">
      {cards.map(({ widget, heading, span, chart, rows, maximum }) => (
        <section className="flint-panel flint-widget" key={widget.key} data-kind={widget.kind}
          data-widget-key={widget.key} aria-label={heading} style={{ '--widget-span': span } as CSSProperties}>
          <h2 data-flint-tooltip={widget.tooltip && t(widget.tooltip)} tabIndex={widget.tooltip && !widget.metricUrl ? 0 : undefined}>{widget.metricUrl
            ? <Link href={widget.metricUrl}>{heading}<Icon name={metricIcon(shell, widget.metricUrl)} /></Link>
            : heading}</h2>
          {widget.failed ? <p className="flint-widget-error" role="status">{t('Unable to load widget.')}</p>
            : widget.kind === 'custom' ? (() => {
              const Custom = widget.component ? customWidgets[widget.component] : undefined
              if (!Custom) return <p className="flint-widget-empty">{widgetEmptyText(widget, language)}</p>
              if (widget.data === undefined && widget.emptyState) {
                return <p className="flint-widget-empty">{widgetEmptyText(widget, language)}</p>
              }
              return <Custom {...shell} widget={widget} data={widget.data} />
            })() : <>
            {widget.value && <div className="flint-metric-card-value-row">
              <strong>{widget.value}</strong>
              {widget.delta?.text && <Badge tone={widget.delta.tone ?? 'neutral'}>{widget.delta.text}</Badge>}
            </div>}
            {widget.chart?.series?.length ? <Chart
              type={widget.chart.type ?? 'line'}
              yLabel={widget.chart.yLabel ? localized(language, widget.chart.yLabel, widget.chart.yLabels) : undefined}
              periods={widget.chart.periods?.map(p => ({ value: p, label: p }))}
              activePeriod={widget.chart.activePeriod}
              series={widget.chart.series.map(s => ({
                key: s.key,
                label: localized(language, s.label, s.labels),
                tone: s.tone,
                points: s.points.map(p => ({
                  label: localized(language, p.label, p.labels),
                  value: p.value,
                  detail: p.detail,
                })),
              }))}
              emptyLabel={widgetEmptyText(widget, language)}
            /> : chart && <svg className="flint-widget-chart" viewBox="0 0 200 50" preserveAspectRatio="none" aria-hidden="true">
              <polygon points={`1,50 ${chart} 199,50`} fill="currentColor" opacity=".09" />
              <polyline points={chart} stroke="currentColor" fill="none" strokeWidth="2.5"
                strokeLinecap="round" strokeLinejoin="round" vectorEffect="non-scaling-stroke" />
            </svg>}
            {rows.length ? <ul className="flint-widget-items">{rows.map((item, i) => (
              <li key={i} data-flint-tooltip={item.tooltip} tabIndex={item.tooltip && !item.url ? 0 : undefined}>
                {item.url ? <Link href={item.url} className={widget.kind === 'actions' ? 'flint-button flint-button-secondary' : ''}>
                  <span>{item.label}</span>{widget.kind === 'actions' && <Icon name="chevron" />}
                </Link> : <span>{item.label}</span>}
                {maximum !== undefined && <progress aria-label={item.label} value={item.value} max={maximum} />}
                <small>{item.detail}</small>
              </li>
            ))}</ul> : !widget.value && !widget.chart?.series?.length && <p className="flint-widget-empty">{widgetEmptyText(widget, language)}</p>}
          </>}
        </section>
      ))}
    </div>
  </>
}
