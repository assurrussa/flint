import assert from 'node:assert/strict'
import test from 'node:test'

import { arrange, chartLine, dashboardLayout, mergeDashboardLayout, moveWidget, showWidget, type Widget } from '../src/shared/dashboard.ts'
import { groupedNavigation } from '../src/shared/navigation.ts'
import { searchOptions } from '../src/shared/recordNavigation.ts'

test('widget preferences reconcile added and removed providers by key', () => {
  const widgets: Widget[] = ['count', 'trend', 'activity'].map(key => ({ key, title: key, kind: 'metric', span: 3 }))
  const layout = dashboardLayout({ workspace: { url: '/prefs', entries: {
    dashboard: { revision: '3', value: { order: ['retired', 'trend', 'missing', 'count'], hidden: ['trend', 'retired'] } },
  } } }, widgets)
  assert.deepEqual(layout, { order: ['trend', 'count', 'activity'], hidden: ['trend'] })
  assert.deepEqual(arrange(widgets, moveWidget(layout, 1, -1)), widgets)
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
