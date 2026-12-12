import { Link } from '@inertiajs/react'
import { useState, type CSSProperties } from 'react'
import type { ShellProps } from '../shared/contracts.ts'
import { arrange, chartLine, dashboardLayout, maxValue, mergeDashboardLayout, moveWidget, showWidget, type Widget } from '../shared/dashboard.ts'
import { localized } from '../shared/locale.ts'
import { saveWorkspace } from '../shared/workspace.ts'
import { useLocale } from './locale.ts'
import '../shared/dashboard.css'

export function DashboardWidgets({ widgets, shell }: { widgets: Widget[], shell: ShellProps }) {
  const { language, t } = useLocale()
  const [layout, setLayout] = useState(() => dashboardLayout(shell, widgets))
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const arranged = arrange(widgets, layout)
  const title = (widget: Widget) => localized(language, widget.title, widget.titles)
  async function save() {
    setBusy(true)
    setError('')
    try { await saveWorkspace(shell, 'dashboard', mergeDashboardLayout(shell, layout)); return true }
    catch (err) { setError((err as Error).message); return false }
    finally { setBusy(false) }
  }
  return <>
    {shell.workspace?.url && <details className="flint-widget-editor">
      <summary className="flint-button flint-button-secondary">{t('Arrange widgets')}</summary>
      {arranged.map((widget, index) => <div key={widget.key}>
        <label><input type="checkbox" checked={!layout.hidden.includes(widget.key)} disabled={busy}
          onChange={() => setLayout(showWidget(layout, widget.key))} /> {title(widget)}</label>
        <button type="button" className="flint-icon-button" disabled={busy || index === 0}
          aria-label={t('Move up') + ' · ' + title(widget)} onClick={() => setLayout(moveWidget(layout, index, -1))}>↑</button>
        <button type="button" className="flint-icon-button" disabled={busy || index + 1 === arranged.length}
          aria-label={t('Move down') + ' · ' + title(widget)} onClick={() => setLayout(moveWidget(layout, index, 1))}>↓</button>
      </div>)}
      {error && <p role="alert">{error}</p>}
      <div>
        <button type="button" disabled={busy} className="flint-button flint-button-secondary"
          onClick={() => setLayout({ order: widgets.map(item => item.key), hidden: [] })}>{t('Reset widgets')}</button>
        <button type="button" disabled={busy} className="flint-button" onClick={event => {
          const editor = event.currentTarget.closest('details')
          void saveWorkspaceAndClose(editor)
        }}>{t('Save')}</button>
      </div>
    </details>}
    <div className="flint-widgets">
      {arranged.filter(widget => !layout.hidden.includes(widget.key)).map(widget => (
        <section className="flint-panel flint-widget" key={widget.key} data-kind={widget.kind} aria-label={title(widget)}
          style={{ '--widget-span': widget.span } as CSSProperties}>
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

  async function saveWorkspaceAndClose(editor: HTMLDetailsElement | null) {
    if (await save() && editor) editor.open = false
  }
}
