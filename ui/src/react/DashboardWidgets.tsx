import { Link } from '@inertiajs/react'
import { useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import type { ShellProps } from '../shared/contracts.ts'
import {
  arrange, chartLine, dashboardLayout, dashboardSnapshot, defaultLayout, maxValue, moveWidget, receiveDashboard,
  resizeWidget, saveDashboardLayout, selectedWidth, showWidget, widgetWidths, type Widget,
} from '../shared/dashboard.ts'
import { localized } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import '../shared/dashboard.css'

export function DashboardWidgets({ widgets, shell }: { widgets: Widget[], shell: ShellProps }) {
  const { language, t } = useLocale()
  const [page] = useState(() => dashboardSnapshot(shell))
  const [layout, setLayout] = useState(() => dashboardLayout(page, widgets))
  useLayoutEffect(() => receiveDashboard(page), [page])
  const [busy, setBusy] = useState(false)
  // A second activation can arrive before React commits the disabled controls.
  const saving = useRef(false)
  const [error, setError] = useState('')
  const editor = useRef<HTMLDetailsElement>(null)
  const widths = shell.workspace?.dashboardWidths
  const arranged = arrange(widgets, layout)
  const title = (widget: Widget) => localized(language, widget.title, widget.titles)
  // Restore before closing. Rapid reopen can coalesce the native toggle events.
  function restoreOnClose() {
    if (!widths || !editor.current?.open) return
    setLayout(dashboardLayout(page, widgets))
    setError('')
  }
  function close() {
    restoreOnClose()
    if (editor.current) editor.current.open = false
    editor.current?.querySelector('summary')?.focus()
  }
  async function save() {
    if (saving.current) return
    saving.current = true
    setBusy(true)
    setError('')
    try {
      await saveDashboardLayout(page, widgets, layout)
      close()
    } catch (err) { setError((err as Error).message) }
    finally {
      saving.current = false
      setBusy(false)
    }
  }
  return <>
    {shell.workspace?.url && <details className="flint-widget-editor" ref={editor} data-widths={widths}>
      <summary className="flint-button flint-button-secondary" aria-disabled={busy}
        onClick={event => saving.current ? event.preventDefault() : restoreOnClose()}>{t('Arrange widgets')}</summary>
      {widths && <p>{t('Widths apply on wide screens.')}</p>}
      {arranged.map((widget, index) => <div key={widget.key} className="flint-widget-row">
        <label><input type="checkbox" checked={!layout.hidden.includes(widget.key)} disabled={busy}
          onChange={() => setLayout(showWidget(layout, widget.key))} /> {title(widget)}</label>
        {widths && <select aria-label={t('Width') + ' · ' + title(widget)} disabled={busy}
          value={selectedWidth(layout, widget.key) ?? ''}
          onChange={event => setLayout(resizeWidget(layout, widget.key, event.currentTarget.value))}>
          <option value="">{t('App default ({span} of 12)', { span: widget.span })}</option>
          {widgetWidths.map(span => <option key={span} value={span}>{t('{span} of 12', { span })}</option>)}
        </select>}
        <button type="button" className="flint-icon-button" disabled={busy || index === 0}
          aria-label={t('Move up') + ' · ' + title(widget)} onClick={() => setLayout(moveWidget(layout, index, -1))}>↑</button>
        <button type="button" className="flint-icon-button" disabled={busy || index + 1 === arranged.length}
          aria-label={t('Move down') + ' · ' + title(widget)} onClick={() => setLayout(moveWidget(layout, index, 1))}>↓</button>
      </div>)}
      {error && <p role="alert">{error}</p>}
      <div className="flint-widget-controls">
        <button type="button" disabled={busy} className="flint-button flint-button-secondary"
          onClick={() => setLayout(defaultLayout(widgets))}>{t('Reset widgets')}</button>
        {widths && <button type="button" disabled={busy} className="flint-button flint-button-secondary"
          onClick={() => { if (!saving.current) close() }}>{t('Cancel')}</button>}
        <button type="button" disabled={busy} className="flint-button" onClick={save}>{t('Save')}</button>
      </div>
    </details>}
    <div className="flint-widgets">
      {arranged.filter(widget => !layout.hidden.includes(widget.key)).map(widget => (
        <section className="flint-panel flint-widget" key={widget.key} data-kind={widget.kind} aria-label={title(widget)}
          style={{ '--widget-span': selectedWidth(layout, widget.key) ?? widget.span } as CSSProperties}>
          <h2>{title(widget)}</h2>
          {widget.failed ? <p role="status">{t('Unable to load widget.')}</p> : <>
            {widget.value && <strong>{widget.value}</strong>}
            {widget.kind === 'chart' && !!widget.items?.length && <svg viewBox="0 0 200 50" aria-hidden="true">
              <polyline points={chartLine(widget)} stroke="currentColor" fill="none" strokeWidth="2" vectorEffect="non-scaling-stroke" />
            </svg>}
            {!!widget.items?.length ? <ul>{widget.items.map((item, i) => {
              const label = localized(language, item.label, item.labels)
              return <li key={i}>
                {item.url ? <Link href={item.url} className={widget.kind === 'actions' ? 'flint-button flint-button-secondary' : ''}>{label}</Link> : <span>{label}</span>}
                {widget.kind === 'distribution' && <progress aria-label={label} value={item.value} max={maxValue(widget)} />}
                <small>{item.detail || (['chart', 'distribution', 'monitor'].includes(widget.kind) ? item.value : '')}</small>
              </li>
            })}</ul> : !widget.value && <p>{t('No data yet.')}</p>}
          </>}
        </section>
      ))}
    </div>
  </>
}
