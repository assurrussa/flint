import type { Localized, ShellProps } from './contracts.ts'
import { readWorkspace } from './workspace.ts'

export interface Widget {
  key: string
  title: string
  titles?: Localized
  kind: 'metric' | 'chart' | 'distribution' | 'list' | 'activity' | 'actions' | 'monitor'
  span: number
  value?: string
  items?: Array<{ label: string, labels?: Localized, url?: string, value: number, detail?: string }>
  failed?: boolean
}

export interface Layout {
  order: string[]
  hidden: string[]
}

export function dashboardLayout(props: ShellProps, widgets: Widget[]): Layout {
  const layout = readWorkspace<Partial<Layout>>(props, 'dashboard')
  const available = widgets.map(widget => widget.key)
  const order = [...new Set([...(layout?.order ?? []), ...available])].filter(key => available.includes(key))
  const hidden = (layout?.hidden ?? []).filter(key => available.includes(key))
  return { order, hidden }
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
  return { order, hidden: [...unavailable, ...layout.hidden] }
}

export function arrange(widgets: Widget[], layout: Layout) {
  return layout.order.flatMap(key => widgets.find(widget => widget.key === key) ?? [])
}

export function moveWidget(layout: Layout, index: number, delta: -1 | 1): Layout {
  const order = [...layout.order]
  if (index < 0 || index >= order.length || index + delta < 0 || index + delta >= order.length) return layout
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
