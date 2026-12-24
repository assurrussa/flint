import type { Localized, NavigationLink, ShellProps } from './contracts.ts'
import { hostLabel, localized, localizedTitle, translate, type Language } from './locale.ts'
import { navigationIcon } from './navigation.ts'
import { readWorkspace, saveWorkspace, workspaceRevision } from './workspace.ts'

export interface Widget {
  tooltip?: string
  key: string
  title: string
  titles?: Localized
  kind: 'metric' | 'chart' | 'distribution' | 'list' | 'activity' | 'actions' | 'monitor' | 'custom'
  component?: string
  span: number
  value?: string
  delta?: { text: string; tone?: 'neutral' | 'info' | 'success' | 'warning' | 'danger' }
  chart?: {
    type?: 'line' | 'area' | 'bar' | 'donut'
    series: Array<{
      key: string
      label: string
      labels?: Localized
      tone?: string
      points: Array<{ label: string; labels?: Localized; value: number; detail?: string }>
    }>
    periods?: string[]
    activePeriod?: string
    yLabel?: string
    yLabels?: Localized
  }
  metricUrl?: string
  items?: Array<{ tooltip?: string, label: string, labels?: Localized, url?: string, value: number, detail?: string, details?: Localized }>
  data?: unknown
  emptyState?: { text: string, translations?: Localized }
  failed?: boolean
}

export function dashboardEmpty({ slots }: ShellProps, widgets?: Widget[], resources?: NavigationLink[]) {
  return !widgets?.length && !resources?.length &&
    !slots?.['dashboard.before']?.length && !slots?.['dashboard.after']?.length
}

export function metricIcon(shell: ShellProps, url: string) {
  const link = shell.navigation?.find(item => item.url === url)
  return navigationIcon(url, link?.id ? shell.navigationBadges?.[link.id]?.icon : undefined, link?.icon)
}

export function widgetDetail(kind: Widget['kind'], item: NonNullable<Widget['items']>[number], language: Language) {
  return localized(language, item.detail ?? '', item.details) ||
    (['chart', 'distribution', 'monitor'].includes(kind) ? item.value : '')
}

export interface CustomWidgetProps<T = unknown> extends ShellProps {
  widget: Widget
  data?: T
}

export interface Layout {
  order: string[]
  hidden: string[]
  spans?: Record<string, number>
}

export const widgetWidths = Array.from({ length: 12 }, (_, i) => i + 1)

export function widgetEmptyText(widget: Widget, language: Language) {
  const empty = widget.emptyState
  return empty?.translations?.[language]?.trim() || empty?.text.trim() || translate(language, 'No data yet.')
}

export function widgetPosition(arranged: Widget[], key: string, language: Language) {
  const index = arranged.findIndex(widget => widget.key === key)
  if (index < 0) return ''
  const widget = arranged[index]
  return translate(language, '{title}, position {position} of {total}.', {
    title: localizedTitle(language, widget), position: index + 1, total: arranged.length,
  })
}

// The keyed row keeps its buttons across moves, even when reordering blurs
// them. At an edge the other arrow is the only one that can still move it.
export function focusMovedWidget(button: HTMLButtonElement) {
  if (!button.closest('details[open]')) return
  if (button.disabled) button.parentElement?.querySelector<HTMLButtonElement>('button:enabled')?.focus()
  else button.focus()
}

export function focusWidgetResult(editor: HTMLDetailsElement | null, selector: 'summary' | '[role="alert"]') {
  // A disabled Save can send focus to the body. A user who has already
  // moved elsewhere while waiting for the response should stay there.
  if (!editor?.isConnected || (document.activeElement !== document.body && !editor.contains(document.activeElement))) return
  editor.querySelector<HTMLElement>(selector)?.focus()
}

type EditorKey = Pick<KeyboardEvent, 'key' | 'repeat' | 'target' | 'currentTarget' | 'defaultPrevented' | 'preventDefault' | 'stopPropagation'>

export function handleEditorKey(event: EditorKey, busy: boolean, close: () => void) {
  // One held key must not activate the opposite arrow or reopen the editor
  // when focus moves to the summary after Cancel or Save.
  if (event.key === 'Enter' && event.repeat && event.target instanceof Element && event.target.matches('button, summary')) {
    event.preventDefault()
    return
  }
  if (event.key !== 'Escape' || event.defaultPrevented || busy || !(event.currentTarget instanceof HTMLDetailsElement) ||
    !event.currentTarget.open) return
  // Let the native picker dismiss itself first. On older browsers that
  // cannot report its state, leave Escape to the select.
  if (event.target instanceof HTMLSelectElement && (!CSS.supports('selector(:open)') || event.target.matches(':open'))) return
  event.preventDefault()
  event.stopPropagation()
  close()
}

// Inertia Back can restore a snapshot from before Save. Use the confirmed
// layout and revision together, only for the same account, panel and editor.
type Page = Pick<ShellProps, 'workspace'>
let confirmed: Page = {}

function latest({ workspace }: Page): Page {
  const page = { workspace }
  const saved = confirmed.workspace
  if (!workspace?.scope || saved?.scope !== workspace.scope || saved.url !== workspace.url ||
    saved.dashboardWidths !== workspace.dashboardWidths) return page
  return workspaceRevision(confirmed, 'dashboard') > workspaceRevision(page, 'dashboard') ? confirmed : page
}

export function receiveDashboard(page: Page) {
  confirmed = page.workspace?.scope ? latest(page) : {}
}

// Each mounted editor needs its own base revision. A late reply to an
// earlier page may update history, but must never advance an open draft.
export function dashboardSnapshot(props: Page): Page {
  const page = latest(props)
  if (!page.workspace) return {}
  const { url, scope, dashboardWidths } = page.workspace
  const dashboard = {
    revision: String(workspaceRevision(page, 'dashboard')),
    value: readWorkspace<Layout>(page, 'dashboard'),
  }
  return { workspace: { url, scope, dashboardWidths, entries: { dashboard } } }
}

export function dashboardKey({ workspace }: ShellProps, widgets: Widget[]) {
  return JSON.stringify([workspace?.scope, workspace?.url, workspace?.entries.dashboard?.revision,
    workspace?.dashboardWidths, widgets.map(widget => widget.key)])
}

export function defaultLayout(widgets: Widget[]): Layout {
  return { order: widgets.map(widget => widget.key), hidden: [] }
}

export function dashboardLayout(props: ShellProps, widgets: Widget[]): Layout {
  const layout = readWorkspace<Partial<Layout>>(props, 'dashboard')
  const available = new Set(widgets.map(widget => widget.key))
  const order = [...new Set([...(layout?.order ?? []), ...available])].filter(key => available.has(key))
  const hidden = (layout?.hidden ?? []).filter(key => available.has(key))
  if (!props.workspace?.dashboardWidths) return { order, hidden }
  const spans = Object.fromEntries(Object.entries(layout?.spans ?? {})
    .filter(([key, span]) => available.has(key) && widgetWidths.includes(span)))
  return { order, hidden, spans }
}

// Only the widgets delivered on this page can be rearranged. Keep other
// widgets in their saved slots when a permission or module temporarily changes.
export function mergeDashboardLayout(props: ShellProps, layout: Layout): Layout {
  const original = readWorkspace<Partial<Layout>>(props, 'dashboard')
  const available = new Set(layout.order)
  let index = 0
  const order = (original?.order ?? []).map(key => available.has(key) ? layout.order[index++] : key)
  order.push(...layout.order.slice(index))
  const unavailable = (original?.hidden ?? []).filter(key => !available.has(key))
  const hidden = [...unavailable, ...layout.hidden]
  if (!props.workspace?.dashboardWidths) return { order, hidden }
  const retained = Object.entries(original?.spans ?? {}).filter(([key]) => !available.has(key))
  const spans = Object.fromEntries([...retained, ...Object.entries(layout.spans ?? {})])
  return { order, hidden, spans }
}

// A numeric choice pins the width even when it equals the application's default.
export function selectedWidth(layout: Layout, key: string) {
  return layout.spans && Object.hasOwn(layout.spans, key) ? layout.spans[key] : undefined
}

export function resizeWidget(layout: Layout, key: string, choice: string): Layout {
  if (choice !== '') return { ...layout, spans: { ...layout.spans, [key]: Number(choice) } }
  const spans = { ...layout.spans }
  delete spans[key]
  return { ...layout, spans }
}

export async function saveDashboardLayout(props: ShellProps, widgets: Widget[], layout: Layout) {
  // Compare only the current page's choices. Providers can appear between visits,
  // and the insertion order of hidden keys and width overrides is immaterial.
  const saved = dashboardLayout(props, widgets)
  if (saved.order.length === layout.order.length && saved.order.every((key, index) =>
    key === layout.order[index] && saved.hidden.includes(key) === layout.hidden.includes(key) &&
    selectedWidth(saved, key) === selectedWidth(layout, key))) return
  await saveWorkspace(props, 'dashboard', mergeDashboardLayout(props, layout))
  receiveDashboard(props)
}

export function arrange(widgets: Widget[], layout: Layout) {
  return layout.order.flatMap(key => widgets.find(widget => widget.key === key) ?? [])
}

// Derive each scale and translation once per visible card. Keep the original
// widget intact for custom renderers and the independent layout editor.
export function dashboardCards(arranged: Widget[], layout: Layout, language: Language) {
  return arranged.filter(widget => !layout.hidden.includes(widget.key)).map(widget => {
    const items = widget.kind === 'custom' || widget.failed ? [] : widget.items ?? []
    const itemLabel = widget.kind === 'actions' ? hostLabel : localized
    return {
      widget,
      heading: localizedTitle(language, widget),
      span: selectedWidth(layout, widget.key) ?? widget.span,
      chart: widget.kind === 'chart' && items.length > 1 ? chartLine(widget) : '',
      maximum: widget.kind === 'distribution' ? maxValue(widget) : undefined,
      rows: items.map(item => ({
        label: itemLabel(language, item.label, item.labels),
        ...(item.tooltip && { tooltip: translate(language, item.tooltip) }),
        detail: widgetDetail(widget.kind, item, language),
        url: item.url,
        value: item.value,
      })),
    }
  })
}

export function moveWidget(layout: Layout, key: string, delta: -1 | 1): Layout {
  // A second click can reach a button before the first move is rendered.
  const index = layout.order.indexOf(key)
  if (index < 0 || index + delta < 0 || index + delta >= layout.order.length) return layout
  const order = [...layout.order]
  order.splice(index + delta, 0, ...order.splice(index, 1))
  return { ...layout, order }
}

export function showWidget(layout: Layout, key: string): Layout {
  return { ...layout, hidden: layout.hidden.includes(key) ? layout.hidden.filter(id => id !== key) : [...layout.hidden, key] }
}

export function chartLine(widget: Widget) {
  const data = (widget.items ?? []).map(point => point.value)
  const min = Math.min(0, ...data)
  const max = Math.max(0, ...data)
  return data.map((value, i) => [1 + 198 * i / Math.max(1, data.length - 1),
    47 - 44 * (value - min) / (max - min || 1)].join(',')).join(' ')
}

export function maxValue(widget: Widget) {
  return Math.max(1, ...(widget.items ?? []).map(point => point.value))
}
