import assert from 'node:assert/strict'
import test from 'node:test'

import {
  arrange, chartLine, dashboardCards, dashboardEmpty, dashboardKey, dashboardLayout, dashboardSnapshot, defaultLayout, mergeDashboardLayout, moveWidget, receiveDashboard, resizeWidget,
  metricIcon, saveDashboardLayout, selectedWidth, showWidget, widgetDetail, widgetEmptyText, widgetPosition, type Widget,
} from '../src/shared/dashboard.ts'
import { ensureLocale, registerMessages } from '../src/shared/locale.ts'
import { groupedNavigation } from '../src/shared/navigation.ts'
import { searchOptions } from '../src/shared/recordNavigation.ts'

await ensureLocale('ru')

test('dashboard shortcuts use the same declared icons and badge overrides as navigation', () => {
  const url = '/staff/posts'
  const navigation = [{ id: 'posts', title: 'Posts', icon: 'document', url }]
  assert.equal(metricIcon({ navigation }, url), 'document')
  assert.equal(metricIcon({ navigation, navigationBadges: { posts: { count: 5 } } }, url), 'document')
  assert.equal(metricIcon({ navigation, navigationBadges: { posts: { icon: 'folder' } } }, url), 'folder')
})

test('the host catalog translates headings and shortcuts while preserving live values', () => {
  registerMessages('ru', { 'Editorial desk': 'Редакция', 'Spring': 'Весна' })
  const item = { label: 'Spring', value: 0 }
  const links: Widget = { key: 'links', title: 'Editorial desk', kind: 'actions', span: 6, items: [item] }
  const list: Widget = { ...links, key: 'list', kind: 'list', titles: { ru: 'Статьи' } }
  const chart: Widget = { key: 'chart', title: 'History', kind: 'chart', span: 6 }
  const [actions, records, history] = dashboardCards([links, list, chart], { order: [], hidden: [] }, 'ru')
  // "History" also exists in Flint's Russian catalog, but the app never translated this title.
  assert.equal(history.heading, 'History')
  assert.equal(actions.heading, 'Редакция')
  assert.equal(actions.rows[0].label, 'Весна')
  assert.equal(records.heading, 'Статьи')
  assert.equal(records.rows[0].label, 'Spring')
  assert.match(widgetPosition([links, list], 'links', 'ru'), /^Редакция,/)
})

test('a dashboard can consist entirely of host content without CRUD', () => {
  assert.equal(dashboardEmpty({}, [], []), true)
  assert.equal(dashboardEmpty({ slots: { 'dashboard.after': [{ id: 'host.after' }] } }), false)
  assert.equal(dashboardEmpty({ slots: { 'dashboard.before': [{ id: 'host.before' }] } }), false)
  assert.equal(dashboardEmpty({}, [{ key: 'links', title: 'Links', kind: 'actions', span: 6 }]), false)
  assert.equal(dashboardEmpty({}, [], [{ title: 'Articles', url: '/panel/articles' }]), false)
})

test('widget details follow the active language and preserve a numeric zero', () => {
  const row = { label: '#1', detail: '3600.00 RUB', details: { ru: '3 600,00 ₽' }, value: 0 }
  assert.equal(widgetDetail('list', row, 'ru'), '3 600,00 ₽')
  assert.equal(widgetDetail('list', row, 'en'), '3600.00 RUB')
  assert.equal(widgetDetail('distribution', { label: 'Draft', value: 0 }, 'ru'), 0)
})

test('visible cards apply the same translations, scale and personal widths without changing the host data', () => {
  const distribution: Widget = {
    key: 'sales', title: 'Orders', titles: { ru: 'Заказы' }, kind: 'distribution', span: 6,
    items: [
      { label: 'Draft', labels: { ru: 'Черновик' }, value: 0, url: '/office/orders?state=draft' },
      { label: 'Paid', value: 7, detail: 'Settled', details: { ru: 'Оплачено' } },
    ],
  }
  const chart: Widget = { key: 'chart', kind: 'chart', title: 'Revenue', span: 6, items: [{ label: 'May', value: 16 }] }
  const hidden: Widget = { key: 'count', kind: 'metric', title: 'Count', span: 3, value: '7' }
  const layout = { order: ['sales', 'chart', 'count'], hidden: ['count'], spans: { sales: 8 } }
  const cards = dashboardCards([distribution, chart, hidden], layout, 'ru')
  assert.equal(cards.length, 2)
  assert.equal(cards[0].widget, distribution)
  assert.equal(cards[0].heading, 'Заказы')
  assert.equal(cards[0].span, 8)
  assert.equal(cards[0].maximum, 7)
  assert.equal(cards[0].rows[0].label, 'Черновик')
  assert.equal(cards[0].rows[0].url, '/office/orders?state=draft')
  assert.equal(cards[0].rows[0].detail, 0)
  assert.equal(cards[0].rows[1].detail, 'Оплачено')
  assert.equal(cards[1].chart, '') // A single observation cannot establish a trend.
  assert.equal(cards[1].rows[0].detail, 16)
  assert.equal(distribution.span, 6)
  assert.equal(distribution.items?.[0].label, 'Draft')
})

test('custom widgets participate in dashboard layout, width overrides and empty state text', () => {
  const custom: Widget = {
    key: 'sales-funnel', title: 'Sales funnel', titles: { ru: 'Воронка' },
    kind: 'custom', component: 'sales.funnel', span: 6, data: { rate: 35 },
    emptyState: { text: 'No funnel data', translations: { ru: 'Нет данных воронки' } },
  }
  const metric: Widget = { key: 'count', title: 'Count', kind: 'metric', span: 6, value: '12' }
  const layout = dashboardLayout({ workspace: { url: '/prefs', dashboardWidths: true, entries: {} } }, [custom, metric])
  assert.deepEqual(layout.order, ['sales-funnel', 'count'])
  const resized = resizeWidget(layout, 'sales-funnel', '8')
  assert.equal(selectedWidth(resized, 'sales-funnel'), 8)
  assert.equal(widgetEmptyText(custom, 'ru'), 'Нет данных воронки')
  assert.deepEqual(arrange([custom, metric], moveWidget(layout, 'count', -1)).map(w => w.key), ['count', 'sales-funnel'])
})

test('widget messages follow the active language and fall back to the host text or the standard message', () => {
  const widget: Widget = {
    key: 'recent', title: 'Changes', titles: { ru: 'Изменения' }, kind: 'activity', span: 6,
  }
  assert.equal(widgetEmptyText(widget, 'ru'), 'Пока нет данных.')
  assert.equal(widgetEmptyText(widget, 'en'), 'No data yet.')
  widget.emptyState = { text: 'No changes yet' }
  assert.equal(widgetEmptyText(widget, 'ru'), 'No changes yet')
  widget.emptyState.translations = { ru: 'Изменений пока нет' }
  assert.equal(widgetEmptyText(widget, 'ru'), 'Изменений пока нет')
  assert.equal(widgetEmptyText(widget, 'en'), 'No changes yet')
  const other = { ...widget, key: 'other' }
  assert.equal(widgetPosition([widget, other], 'recent', 'ru'), 'Изменения, позиция 1 из 2.')
  assert.equal(widgetPosition([other, widget], 'recent', 'en'), 'Changes, position 2 of 2.')
  assert.equal(widgetPosition([other], 'recent', 'en'), '')
})

test('widget preferences reconcile added and removed providers by key', () => {
  const widgets: Widget[] = ['count', 'trend', 'activity'].map(key => ({ key, title: key, kind: 'metric', span: 3 }))
  const layout = dashboardLayout({ workspace: { url: '/prefs', entries: {
    dashboard: { revision: '3', value: { order: ['retired', 'trend', 'missing', 'count'], hidden: ['trend', 'retired'] } },
  } } }, widgets)
  assert.deepEqual(layout, { order: ['trend', 'count', 'activity'], hidden: ['trend'] })
  const moved = moveWidget(layout, 'count', -1)
  assert.deepEqual(arrange(widgets, moved), widgets)
  assert.equal(moveWidget(moved, 'count', -1), moved)
  assert.deepEqual(showWidget(layout, 'trend').hidden, [])
  assert.deepEqual(layout.hidden, ['trend'])
  const constant = { ...widgets[0], items: [{ label: 'January', value: 0 }, { label: 'February', value: 0 }] }
  assert.equal(chartLine(constant), '1,47 199,47')
})

test('favorites and the command palette use authorized, translated links only', () => {
  const links = [{ id: 'products', title: 'Products', url: '/staff/products' }]
  const groups = groupedNavigation({ navigation: links }, 'ru', ['hidden', 'products'])
  assert.equal(groups.length, 1)
  assert.ok('group' in groups[0])
  assert.deepEqual(groups[0].children.map(link => link.id), ['products'])
  const records = [{ title: 'Lamp', group: 'Products', groups: { ru: 'Товары' }, url: '/staff/navigation/records/products/1' }]
  const options = searchOptions({ searchItems: links }, 'ru', 'Lamp', records)
  assert.equal(options[0].heading, 'Товары')
  assert.equal(searchOptions({}, 'en', '', records)[0].heading, 'Recent records')
})

test('editing visible widgets preserves the position and visibility of temporarily unavailable widgets', () => {
  const before = { order: ['count', 'inventory', 'trend'], hidden: ['inventory', 'trend'] }
  const props = { workspace: { url: '/prefs', entries: { dashboard: { revision: '4', value: before } } } }
  const merged = mergeDashboardLayout(props, { order: ['trend', 'count', 'activity'], hidden: ['count'] })
  assert.deepEqual(merged, { order: ['trend', 'inventory', 'count', 'activity'], hidden: ['inventory', 'count'] })
  const restored: Widget[] = ['count', 'inventory', 'trend', 'activity'].map(key => ({ key, title: key, kind: 'metric', span: 3 }))
  const reloaded = { workspace: { url: '/prefs', entries: { dashboard: { revision: '5', value: merged } } } }
  assert.deepEqual(dashboardLayout(reloaded, restored), merged)
  assert.deepEqual(before.hidden, ['inventory', 'trend'])
})

const cards: Widget[] = ['total', 'actions'].map(key => ({ key, title: key, kind: 'metric', span: 3 }))

test('a network failure shows a safe message and leaves the draft and confirmed layout separate', async t => {
  const page = { workspace: { url: '/prefs', dashboardWidths: true, entries: {} } }
  const saved = dashboardLayout(page, cards)
  const draft = resizeWidget(saved, 'total', '6')
  t.mock.method(globalThis, 'fetch', async () => { throw new TypeError('private transport detail') })
  await assert.rejects(saveDashboardLayout(page, cards, draft), { message: 'Could not save settings.' })
  assert.equal(selectedWidth(draft, 'total'), 6)
  assert.deepEqual(dashboardLayout(page, cards), saved)
})

test('a numeric width pins even the current default and can be cleared without a reload', async t => {
  const url = '/office/settings/workspace'
  const props = { workspace: { url, dashboardWidths: true, entries: {} } }
  const requests: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (path: string, init: RequestInit) => {
    assert.equal(path, url)
    const body = JSON.parse(String(init.body))
    requests.push(body)
    return Response.json({ revision: String(requests.length), value: body.value })
  })
  const initial = dashboardLayout(props, cards)
  await saveDashboardLayout(props, cards, initial)
  assert.equal(requests.length, 0)
  const pinned = resizeWidget(initial, 'total', '3')
  await saveDashboardLayout(props, cards, pinned)
  assert.deepEqual(requests, [{ key: 'dashboard', revision: '0', value: pinned }])
  const changed = cards.map(widget => ({ ...widget, span: 6 }))
  const saved = dashboardLayout(props, changed)
  assert.equal(selectedWidth(saved, 'total'), 3)
  assert.equal(selectedWidth(initial, 'total'), undefined)
  assert.equal(selectedWidth(showWidget(saved, 'total'), 'total'), 3)
  await saveDashboardLayout(props, changed, saved)
  await saveDashboardLayout(props, changed, resizeWidget(saved, 'total', ''))
  assert.equal(requests.length, 2)
  assert.deepEqual(requests[1], { key: 'dashboard', revision: '1', value: { ...pinned, spans: {} } })
  assert.equal(selectedWidth(dashboardLayout(props, changed), 'total'), undefined)
  assert.deepEqual(props.workspace.entries, {})
})

test('reset clears only available overrides and keeps missing providers in their saved positions', () => {
  const value = { order: ['actions', 'removed', 'total'], hidden: ['actions', 'removed'], spans: { actions: 12, removed: 1, total: 3 } }
  const workspace = { url: '/prefs', dashboardWidths: true, entries: { dashboard: { revision: '1', value } } }
  const active = dashboardLayout({ workspace }, cards)
  assert.deepEqual(active, { order: ['actions', 'total'], hidden: ['actions'], spans: { actions: 12, total: 3 } })
  const reset = mergeDashboardLayout({ workspace }, defaultLayout(cards))
  assert.deepEqual(reset, { order: ['total', 'removed', 'actions'], hidden: ['removed'], spans: { removed: 1 } })
  const restored = [...cards, { ...cards[0], key: 'removed' }]
  assert.deepEqual(dashboardLayout({ workspace: { ...workspace, entries: { dashboard: { revision: '2', value: reset } } } }, restored), reset)
  const legacy = { workspace: { ...workspace, dashboardWidths: undefined } }
  assert.deepEqual(dashboardLayout(legacy, cards), { order: ['actions', 'total'], hidden: ['actions'] })
  assert.deepEqual(mergeDashboardLayout(legacy, active), { order: value.order, hidden: ['removed', 'actions'] })
})

test('Back uses the confirmed dashboard revision only for the same account, panel and mode', async t => {
  const workspace = { url: '/office/settings/workspace', scope: 'history-owner', dashboardWidths: true, entries: {} }
  const sent: string[] = []
  t.mock.method(globalThis, 'fetch', async (_path: string, init: RequestInit) => {
    const body = JSON.parse(String(init.body))
    sent.push(body.revision)
    return Response.json({ revision: String(Number(body.revision) + 1), value: body.value })
  })
  const initial = defaultLayout(cards)
  const saved = resizeWidget(initial, 'total', '6')
  await saveDashboardLayout({ workspace }, cards, saved)
  const oldPage = dashboardSnapshot({ workspace: structuredClone(workspace) })
  assert.deepEqual(dashboardLayout(oldPage, cards), saved)
  await saveDashboardLayout(oldPage, cards, saved)
  assert.deepEqual(sent, ['0'])
  for (const change of [{ scope: 'other' }, { url: '/staff/settings/workspace' }, { scope: undefined }, { dashboardWidths: false }]) {
    const layout = dashboardLayout(dashboardSnapshot({ workspace: { ...workspace, ...change } }), cards)
    assert.equal(selectedWidth(layout, 'total'), undefined)
  }
  const newer = { revision: '3', value: resizeWidget(initial, 'total', '12') }
  receiveDashboard({ workspace: { ...workspace, entries: { dashboard: newer } } })
  const restored = dashboardSnapshot(oldPage)
  assert.deepEqual(dashboardLayout(oldPage, cards), saved)
  assert.deepEqual(dashboardLayout(restored, cards), newer.value)
  await saveDashboardLayout(restored, cards, initial)
  assert.deepEqual(sent, ['0', '3'])
  receiveDashboard({})
})

test('provider keys are data, including names on Object.prototype', () => {
  const keys = ['__proto__', 'constructor', 'toString']
  const widgets = keys.map(key => ({ ...cards[0], key }))
  const workspace = { url: '/prefs', dashboardWidths: true, entries: {} }
  let draft = dashboardLayout({ workspace }, widgets)
  for (const key of keys) {
    assert.equal(selectedWidth(draft, key), undefined)
    draft = resizeWidget(draft, key, '7')
  }
  const value = mergeDashboardLayout({ workspace }, draft)
  assert.deepEqual(value.spans, Object.fromEntries(keys.map(key => [key, 7])))
  const loaded = dashboardLayout({ workspace: { ...workspace, entries: { dashboard: { revision: '1', value } } } }, widgets)
  assert.deepEqual(loaded, value)
  for (const key of keys) assert.equal(selectedWidth(resizeWidget(loaded, key, ''), key), undefined)
})

test('new providers and reordered sets alone never trigger a write, errors keep the confirmed choices', async t => {
  const value = { order: ['total'], hidden: ['actions', 'total'], spans: { actions: 1, total: 3 } }
  const workspace = { url: '/prefs', scope: 'one', dashboardWidths: true, entries: { dashboard: { revision: '2', value } } }
  const requests = t.mock.method(globalThis, 'fetch', async () => Response.json({ code: 'workspace_too_large' }, { status: 422 }))
  const initial = dashboardLayout({ workspace }, cards)
  await saveDashboardLayout({ workspace }, cards, { ...initial, hidden: ['total', 'actions'], spans: { total: 3, actions: 1 } })
  assert.equal(requests.mock.callCount(), 0)
  await assert.rejects(saveDashboardLayout({ workspace }, cards, defaultLayout(cards)), /size limit/)
  assert.equal(requests.mock.callCount(), 1)
  assert.deepEqual(dashboardLayout({ workspace }, cards), initial)
  const key = dashboardKey({ workspace }, cards)
  assert.notEqual(dashboardKey({ workspace: { ...workspace, scope: 'two' } }, cards), key)
  assert.notEqual(dashboardKey({ workspace: { ...workspace, dashboardWidths: false } }, cards), key)
  assert.notEqual(dashboardKey({ workspace }, cards.slice(1)), key)
})
