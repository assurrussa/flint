import { ensureLocale } from '../src/shared/locale.ts'
import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

import type { Field, ListProps, ListRecord, RecordAction } from '../src/shared/contracts.ts'
import { appliedSearchFilters, createListActions, entryValue, formQuerySuffix, listFilterLinks, listFilterURL, listFilters, listResult, listSearchFilters, pageURL, recordChanges, rowActionGroups, selectableRows, toggleChecked, watchListNavigation, withoutListFilter } from '../src/shared/list.ts'
import { recordDetailProps, viewedRecord } from '../src/shared/recordDetail.ts'
import { actionCatalog, actionFields, actionPayload, fieldBadge, recordActionControls } from '../src/shared/recordActions.ts'

const props: ListProps = {
  resource: { key: 'categories', title: 'Categories', fields: [], url: '/admin/categories', canCreate: false },
  filters: { name: 'Office supplies' }, page: 3, pageSize: 20, total: 41,
}
const row: ListRecord = { id: '41', deleteUrl: '/admin/categories/41', revision: '3', values: { name: 'Office supplies' } }

const products: ListProps = {
  resource: {
    key: 'products', title: 'Products', fields: [], url: '/office/products', canCreate: false, softDelete: true,
    filters: [{ key: 'q', label: 'Search', kind: 'search' }, { key: 'deleted', label: 'Deleted', kind: 'toggle' }],
    presentation: { grid: { emptyState: { text: 'No products', translations: { ru: ' Пока нет товаров ' } } } },
  },
  page: 1, pageSize: 20, total: 0, rows: [],
}

await ensureLocale('ru')

test('resource results describe the applied query, regardless of creation rights, sort or view name', () => {
  const cases: [Record<string, string>, string, number][] = [
    [{}, 'Пока нет товаров', 0],
    [{ q: '', deleted: 'false' }, 'Пока нет товаров', 0],
    [{ q: '  ' }, 'По вашему запросу ничего не найдено.', 0],
    [{ q: 'coat' }, 'По вашему запросу ничего не найдено.', 0],
    [{ q: 'coat', 'stores.name': 'Main' }, 'По запросу с этими фильтрами ничего не найдено.', 1],
    [{ available: 'false', count: '0', seller: '' }, 'Нет записей с такими фильтрами.', 2],
    [{ deleted: 'true' }, 'Корзина пуста.', 1],
    [{ deleted: 'TRUE', q: 'coat' }, 'По вашему запросу ничего не найдено.', 1],
    [{ deleted: '1', available: 'false' }, 'Нет записей с такими фильтрами.', 2],
    [{ deleted: 't', q: 'coat', price: '0' }, 'По запросу с этими фильтрами ничего не найдено.', 2],
  ]
  for (const [filters, label, count] of cases) {
    const state = listResult({ ...products, filters, formQuery: 'view=by-name', sort: { key: 'name', direction: 'ascending' } }, 'ru', false, false)
    assert.equal(state.empty.label, label)
    assert.equal(state.filterCount, count)
  }
  const plain = { ...products.resource, softDelete: false, canCreate: true }
  for (const filters of [{ deleted: 'true' }, { search: 'Office' }]) {
    const result = listResult({ ...products, resource: plain, filters }, 'en', false, false)
    assert.equal(result.empty.label, 'No records match these filters.')
    assert.equal(result.empty.hint, 'Try changing or resetting the filters.')
  }
})

test('an empty exact filter is meaningful on a local field but ignored for relations', () => {
  const field: Field = { key: 'name', label: 'Name', kind: 'text', read: true, filter: true, create: false, update: false, required: false, nullable: false }
  const resource = { ...products.resource, fields: [field, { ...field, key: 'shops.name' }] }
  const query = (filters: Record<string, string>) => listResult({ ...products, resource, filters }, 'en', false, false)
  assert.equal(query({ name: '' }).filterCount, 1)
  assert.equal(query({ 'shops.name': '' }).empty.label, 'No products')
  assert.equal(query({ 'shops.name': '', deleted: 'true' }).empty.label, 'Trash is empty.')
})

test('active filters follow descriptor order and translate public labels, badges, booleans and empty values', () => {
  const base: Field = { key: 'name', label: 'Name', kind: 'text', read: true, filter: true, create: false, update: false, required: false, nullable: false }
  const status: Field = { ...base, key: 'status', label: 'Status', badges: {
    open: { label: 'Open', labels: { ru: 'Открыт' }, tone: 'info' },
  } }
  const page: ListProps = {
    ...products, resource: { ...products.resource, fields: [base, status], filters: [
      ...products.resource.filters!, status, base,
      { key: 'active', label: 'Active', kind: 'boolean' },
      { key: 'zero', label: 'Minimum', kind: 'integer' },
      { key: 'stores.name', label: 'Stores', labels: { ru: 'Магазины' }, kind: 'text' },
      { key: 'external', label: 'External', kind: 'custom' },
    ] },
    filters: { q: 'Lamp', 'stores.name': 'City', name: '', zero: '0', active: 'false', status: 'open', deleted: '1', external: 'opaque' },
  }
  const ru = listResult(page, 'ru', false, false)
  assert.equal(ru.filterCount, ru.activeFilters.length)
  assert.deepEqual(ru.activeFilters, [
    { key: 'deleted', label: 'Deleted', value: '' },
    { key: 'status', label: 'Status', value: 'Открыт' },
    { key: 'name', label: 'Name', value: 'Пустая строка' },
    { key: 'active', label: 'Active', value: 'Нет' },
    { key: 'zero', label: 'Minimum', value: '0' },
    { key: 'stores.name', label: 'Магазины', value: 'City' },
    { key: 'external', label: 'External', value: '' },
  ])
  const en = listResult({ ...page, filters: { active: 'T', 'stores.name': '', deleted: 'false', status: 'open' } }, 'en', false, false)
  assert.deepEqual(en.activeFilters.map(filter => filter.value), ['Open', 'Yes'])
  assert.deepEqual(listResult({ ...page, filters: { unknown: 'private' } }, 'en', false, false).activeFilters, [])
})

test('boolean selects retain the accepted spelling in a saved or direct URL', () => {
  const resource = { ...products.resource, filters: [{ key: 'enabled', label: 'Enabled', kind: 'boolean' }] }
  for (const enabled of ['1', 'true', 'T', 'True', '0', 'false', 'F', 'FALSE']) {
    const [filter] = listFilters({ resource, filters: { enabled } }, 'en')
    const expected = ['1', 'true', 'T', 'True'].includes(enabled) ? 'Yes' : 'No'
    assert.equal(filter.choices?.find(choice => choice.value === enabled)?.label, expected)
  }
})

const checked: Field = {
  key: 'checked', label: 'Review', labels: { ru: 'Обработка' }, kind: 'boolean', read: true, filter: true,
  create: false, update: false, nullable: true, required: false,
  badges: {
    false: { label: 'Pending', labels: { ru: 'К обработке' }, tone: 'neutral' },
    true: { label: 'Reviewed', labels: { ru: 'Обработано' }, tone: 'success' },
  },
}
const claims: ListProps = {
  ...products,
  resource: {
    ...products.resource, fields: [checked], filters: [{ key: 'checked', label: 'Review', kind: 'boolean' }],
    presentation: { grid: { filterLinks: {
      key: 'checked', values: ['false', 'true'], labels: { false: { ru: 'Не обработаны', 'ru-KZ': 'Ожидают' } },
    } } },
  },
}

test('boolean links use the applied spelling, while the form, chip and cell keep the field labels', () => {
  for (const [value, aliases] of [
    [true, ['true', '1', 't', 'T', 'True', 'TRUE']],
    [false, ['false', '0', 'f', 'F', 'False', 'FALSE']],
  ] as const) {
    const label = value ? 'Обработано' : 'К обработке'
    assert.equal(fieldBadge(checked, value, 'ru')?.label, label)
    for (const raw of aliases) {
      const page = { ...claims, filters: { checked: raw } }
      const result = listResult(page, 'ru', false, false)
      assert.equal(result.filterLinks?.items.find(item => item.active)?.value, String(value))
      assert.equal(result.showFilterStrip, false)
      assert.equal(result.activeFilters[0].value, label)
      const choice = result.filterFields[0].choices?.find(choice => choice.value === raw)
      assert.equal(choice?.label, label)
      const data = new FormData()
      data.set('filter.checked', choice!.value)
      assert.equal(listFilterURL(page, data), '/office/products?filter.checked=' + raw)
    }
  }
  assert.equal(fieldBadge(checked, null, 'ru'), undefined)
  for (const raw of ['', 'unknown', 'TrUe', 'fAlSe', ' 0']) {
    const result = listResult({ ...claims, filters: { checked: raw } }, 'ru', false, false)
    assert.equal(result.filterLinks?.items.some(item => item.active), false)
    assert.equal(result.filterFields[0].choices?.some(choice => choice.value === raw), false)
    assert.equal(result.activeFilters[0].value, raw || 'Пустая строка')
  }
})

test('overrides apply to links only, with locale fallback and an independent All link', () => {
  const filters = { q: ' Park ', entity_id: '7', viewed: '0', checked: 'F' }
  const page: ListProps = {
    ...claims, filters, sort: { key: 'id', direction: 'descending' }, page: 2, formQuery: 'page=2&cursor=next',
    gridPager: { sizes: [{ size: 20, url: '/office/products' }] },
  }
  const base = '/office/products?view=team&perPage=20&sort=-id&filter.q=+Park+&filter.entity_id=7&filter.viewed=0'
  const result = listResult(page, 'ru', false, false, 'team')
  assert.deepEqual(result.filterLinks?.items, [
    { value: '', label: 'Все', url: base, active: false },
    { value: 'false', label: 'Не обработаны', url: base + '&filter.checked=false', active: true },
    { value: 'true', label: 'Обработано', url: base + '&filter.checked=true', active: false },
  ])
  assert.equal(result.showFilterStrip, true)
  assert.equal(result.activeFilters[0].value, 'К обработке')
  assert.equal(listFilterLinks(page, 'ru-KZ')?.items[1].label, 'Ожидают')
  assert.equal(listFilterLinks(page, 'ru-RU')?.items[1].label, 'Не обработаны')
  assert.equal(listFilterLinks(page, 'en')?.items[1].label, 'Pending')
  assert.equal(listFilterLinks(claims, 'ru')?.items[0].active, true)
  assert.equal(filters.checked, 'F')
})

test('a single boolean shortcut leaves the other value available and keeps toggle scopes separate', () => {
  const field = { ...checked, badges: { false: checked.badges!.false } }
  const resource = { ...claims.resource, fields: [field], presentation: { grid: { filterLinks: {
    key: 'checked', values: ['false'],
  } } } }
  const result = listResult({ ...claims, resource, filters: { checked: '1' } }, 'en', false, false)
  assert.deepEqual(result.filterLinks?.items.map(item => item.label), ['All', 'Pending'])
  assert.equal(result.showFilterStrip, true)
  assert.equal(result.activeFilters[0].value, 'Yes')
  for (const kind of ['toggle', 'integer', 'text']) {
    const filters = [{ key: 'checked', label: 'Review', kind }]
    assert.equal(listFilterLinks({ ...claims, resource: { ...resource, filters } }, 'en'), undefined)
  }
})

test('a default-on scope sends false when unchecked and resets to its declared default', () => {
  const page: ListProps = { ...products, resource: { ...products.resource, filters: [
    ...products.resource.filters!,
    { key: 'public', label: 'Public', kind: 'toggle', defaultChecked: true },
    { key: 'legacy', label: 'Legacy', kind: 'toggle' },
  ] }, filters: { q: 'coat', legacy: 'true' } }
  const form = new FormData()
  form.set('filter.q', 'coat')
  const [scope] = listFilters(page, 'en').filter(filter => filter.key === 'public')
  assert.equal(toggleChecked(undefined, scope.defaultChecked), true)
  assert.equal(toggleChecked('', scope.defaultChecked), true)
  assert.equal(toggleChecked('false', scope.defaultChecked), false)
  assert.equal(listFilterURL(page, form), '/office/products?filter.q=coat&filter.public=false')
  page.filters = { q: 'coat', public: 'false' }
  assert.equal(withoutListFilter(page, 'public'), '/office/products?filter.q=coat')
  assert.equal(pageURL({ ...page, filters: appliedSearchFilters(page) }), '/office/products?filter.q=coat')
  form.set('filter.public', 'true')
  assert.equal(listFilterURL(page, form), '/office/products?filter.q=coat&filter.public=true')
})

test('applying the filter form preserves exact empty strings and explicit toggle values from saved views', () => {
  const name: Field = { key: 'name', label: 'Name', kind: 'text', read: true, filter: true, create: false, update: false, required: false, nullable: false }
  const page: ListProps = {
    ...products, sort: { key: 'name', direction: 'descending' }, gridPager: { sizes: [{ size: 20, url: '/office/products' }] },
    resource: { ...products.resource, fields: [name, { ...name, key: 'shops.name' }], filters: [
      ...products.resource.filters!, name, { ...name, key: 'shops.name' },
      { key: 'active', label: 'Only active', kind: 'toggle' },
      { key: 'count', label: 'Count', kind: 'integer' },
    ] },
    filters: { q: ' item ', name: '', 'shops.name': '', active: 'F', deleted: 'false' },
  }
  const form = new FormData()
  form.set('filter.q', ' item ')
  form.set('filter.name', '')
  form.set('filter.shops.name', '')
  form.set('filter.count', '0')
  assert.equal(listFilterURL(page, form, '~'),
    '/office/products?view=%7E&perPage=20&sort=-name&filter.q=+item+&filter.name=&filter.active=F&filter.count=0')
  form.set('filter.active', 'true')
  assert.equal(new URL(listFilterURL(page, form), 'https://example.test').searchParams.get('filter.active'), 'true')
  form.delete('filter.active')
  const changed = { ...page, filters: { active: 'true', name: 'old' } }
  assert.equal(listFilterURL(changed, form), '/office/products?perPage=20&sort=-name&filter.q=+item+&filter.count=0')
})

test('filter links reuse public badge labels and change one condition on the first page', () => {
  const status: Field = {
    key: 'status', label: 'Status', labels: { ru: 'Статус' }, kind: 'text', read: true, filter: true,
    create: false, update: false, required: false, nullable: false,
    badges: {
      draft: { label: 'Draft', labels: { ru: 'Черновик' }, tone: 'neutral' },
      done: { label: 'Done', labels: { ru: 'Выполнен' }, tone: 'success' },
    },
  }
  const resource = { ...products.resource, fields: [status], filters: [status],
    presentation: { grid: { filterLinks: { key: 'status', values: ['done', 'draft'] } } } }
  const filters = { q: ' Lamp ', 'seller.name': 'A&B', fulfillment: 'pickup', status: 'draft' }
  const page: ListProps = { ...products, resource, filters, page: 5, formQuery: 'page=5&cursor=old',
    sort: { key: 'name', direction: 'descending' }, gridPager: { sizes: [{ size: 20, url: '/office/products' }] } }
  const base = '/office/products?view=%7E&perPage=20&sort=-name&filter.q=+Lamp+&filter.seller.name=A%26B&filter.fulfillment=pickup'
  assert.deepEqual(listFilterLinks(page, 'ru', '~'), { label: 'Статус', items: [
    { value: '', label: 'Все', url: base, active: false },
    { value: 'done', label: 'Выполнен', url: base + '&filter.status=done', active: false },
    { value: 'draft', label: 'Черновик', url: base + '&filter.status=draft', active: true },
  ] })
  for (const value of ['', 'retired']) {
    const links = listFilterLinks({ ...page, filters: { status: value } }, 'en', 'team')
    assert.equal(links?.items.some(item => item.active), false)
    assert.equal(links?.items[0].url, '/office/products?view=team&perPage=20&sort=-name')
  }
  assert.equal(listFilterLinks({ ...page, filters: {} }, 'en')?.items[0].active, true)
  const strip = (filters: Record<string, string>) => listResult({ ...page, filters }, 'en', false, false).showFilterStrip
  assert.equal(strip({ status: 'draft' }), false)
  assert.equal(strip({ status: 'retired' }), true)
  assert.equal(strip({ status: '' }), true)
  assert.equal(strip(filters), true)
  assert.equal(filters.status, 'draft')
  assert.equal(listFilterLinks(products, 'en'), undefined)
  for (const change of [{ filters: [] }, { fields: [{ ...status, read: false }] }, { fields: [{ ...status, hideOnIndex: true }] }]) {
    assert.equal(listFilterLinks({ ...page, resource: { ...resource, ...change } }, 'en'), undefined)
  }
})

test('text links preserve literal boolean-like values and support their own translated labels', () => {
  const field = { ...checked, kind: 'text', badges: {
    '0': { label: 'Unknown', tone: 'neutral' as const }, false: checked.badges!.false,
  } }
  const resource = { ...claims.resource, fields: [field], filters: [field], presentation: { grid: { filterLinks: {
    key: 'checked', values: ['false', '0'], labels: { '0': { en: 'Not specified' } },
  } } } }
  const result = listResult({ ...claims, resource, filters: { checked: '0' } }, 'en', false, false)
  assert.deepEqual(result.filterLinks?.items.map(item => [item.label, item.active]),
    [['All', false], ['Pending', false], ['Not specified', true]])
  assert.equal(result.activeFilters[0].value, 'Unknown')
})

test('removing one condition preserves the exact query, pinned view hint, order and size without page position', () => {
  const filters = { q: ' Lamp ', name: '', deleted: 'true', 'stores.name': 'Main' }
  const page: ListProps = { ...products, filters, sort: { key: 'name', direction: 'descending' }, page: 5,
    gridPager: { sizes: [{ size: 20, url: '/office/products' }] }, formQuery: 'page=5&cursor=old',
    gridScroll: { data: [row] } }
  assert.equal(withoutListFilter(page, 'stores.name', '~'),
    '/office/products?view=%7E&perPage=20&sort=-name&filter.q=+Lamp+&filter.name=&filter.deleted=true')
  assert.equal(withoutListFilter(page, 'deleted'),
    '/office/products?perPage=20&sort=-name&filter.q=+Lamp+&filter.name=&filter.stores.name=Main')
  assert.equal(withoutListFilter({ ...products, filters: { name: 'Desk' } }, 'name', '~'), '/office/products?view=%7E')
  assert.deepEqual(filters, { q: ' Lamp ', name: '', deleted: 'true', 'stores.name': 'Main' })
})

test('an empty resource falls back to plain text, then the built-in message for older servers', () => {
  const text = '<b>Products</b>'
  const resource = { ...products.resource, presentation: { grid: { emptyState: { text, translations: { ru: '  ' } } } } }
  for (const language of ['ru', 'en'] as const) {
    assert.equal(listResult({ ...products, resource }, language, false, false).empty.label, text)
  }
  const old = { ...products, resource: { ...products.resource, presentation: undefined } }
  assert.equal(listResult(old, 'en', false, false).empty.label, 'No records available yet.')
  assert.equal(listResult(old, 'ru', false, false).empty.label, 'Пока нет доступных записей.')
})

test('visible rows, pending visits and refresh failures take precedence over page recovery', () => {
  const first = '/office/products?filter.q=coat'
  const page = { ...products, filters: { q: 'coat' }, total: -1, gridPager: { first, refresh: first } }
  const result = (p: ListProps, pending = false, failed = false) => listResult(p, 'en', pending, failed)
  assert.equal(result(page).empty.label, 'No records on this page.')
  assert.equal(result({ ...page, page: 12, total: 3 }).empty.label, 'No records on this page.')
  assert.equal(result({ ...page, gridScroll: { data: [] }, gridAutoLoad: true }).empty.label, 'No records on this page.')
  assert.deepEqual(result(page, true).empty, { label: 'Loading records…' })
  assert.deepEqual(result(page, false, true).empty, { label: '' })
  for (const visible of [{ ...page, rows: [row] }, { ...page, gridScroll: { data: [row] } }]) {
    assert.deepEqual(result(visible).rows, [row])
    assert.deepEqual(result(visible).empty, { label: '' })
    assert.deepEqual(result(visible, true).empty, { label: '' })
    assert.deepEqual(result(visible, false, true).rows, [row])
  }
})

test('clearing search drops page and cursor, retaining trash, sort, view hint and selected size', () => {
  const filters = { q: 'coat', deleted: 'true', 'stores.name': 'Main' }
  for (const position of [{ page: 999, formQuery: 'page=999' }, { page: 1, formQuery: 'cursor=next' }]) {
    const current: ListProps = { ...products, ...position, filters, sort: { key: 'name', direction: 'descending' },
      gridPager: { sizes: [{ size: 20, url: '/office/products' }] } }
    const url = pageURL({ ...current, filters: listSearchFilters(filters, 'q', '') }, '~')
    assert.equal(url, '/office/products?view=%7E&perPage=20&sort=-name&filter.deleted=true&filter.stores.name=Main')
  }
  assert.equal(filters.q, 'coat')
})

test('reset filters keeps the exact search applied by the host', () => {
  for (const q of [' pickup ', '   ']) {
    assert.deepEqual(appliedSearchFilters({ ...products, filters: { q, deleted: 'true', status: '' } }), { q })
  }
  assert.deepEqual(appliedSearchFilters({ ...products, filters: { status: 'available' } }), {})
})

test('export waits for the last list visit and ignores background requests', () => {
  const events = new EventTarget()
  const router = {
    on(name: string, listener: EventListener) {
      events.addEventListener(name, listener)
      return () => events.removeEventListener(name, listener)
    },
  } as unknown as Parameters<typeof watchListNavigation>[0]
  const emit = (name: string, id: string, options = {}) =>
    events.dispatchEvent(new CustomEvent(name, { detail: { visit: { id, ...options } } }))
  let pending = false
  const stop = watchListNavigation(router, value => { pending = value })
  emit('start', 'reload', { async: true })
  emit('start', 'prefetch', { prefetch: true })
  assert.equal(pending, false)
  emit('start', 'filter')
  emit('start', 'sort')
  emit('finish', 'filter', { interrupted: true })
  assert.equal(pending, true)
  emit('finish', 'sort', { cancelled: true })
  assert.equal(pending, false)
  stop()
  emit('start', 'after unmount')
  assert.equal(pending, false)
})

test('stock form links use the server query and the visible position for infinite lists', () => {
  const query = 'filter.name=Office+supplies&perPage=20&sort=-name'
  const formQuery = query + '&page=4'
  assert.equal(formQuerySuffix({}, '?page=3'), '')
  assert.equal(formQuerySuffix({ formQuery }, '?page=3'), '?' + formQuery)
  const gridScroll = { data: [row] }
  const canonical = 'cursor=a%2Fb%3D&filter.name=~%2A&sort=name'
  assert.equal(formQuerySuffix({ formQuery: canonical, gridScroll }, '?cursor=a%2Fb%3D'), '?' + canonical)
  assert.equal(formQuerySuffix({ formQuery, gridScroll }, '?page=2&filter.name=other&extra=value'), '?filter.name=Office+supplies&page=2&perPage=20&sort=-name')
  assert.equal(formQuerySuffix({ formQuery, gridScroll }, '?cursor=a%2Fb%3D'), '?cursor=a%2Fb%3D&' + query)
  assert.equal(formQuerySuffix({ formQuery: 'cursor=next', gridScroll }, ''), '')
})

function mockBrowser(t: TestContext, status: number, body: object) {
  const globals = { document: { querySelector: () => null }, window: { location: { href: 'https://app.test/admin/categories?page=3' } } }
  for (const [name, value] of Object.entries(globals)) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => {
      if (previous) Object.defineProperty(globalThis, name, previous)
      else Reflect.deleteProperty(globalThis, name)
    })
  }
  const requests: unknown[] = []
  t.mock.method(globalThis, 'fetch', async (_: string, init: RequestInit) => {
    requests.push(JSON.parse(String(init.body)))
    return Response.json(body, { status })
  })
  return requests
}

function mockRouter(total: number, fail = false, refreshed: Partial<ListProps> = {}) {
  const visits: unknown[] = []
  const resets: string[][] = []
  type VisitOptions = {
    reset?: string[]
    onStart: () => void
    onBeforeUpdate?: (page: object) => void
    onSuccess: (page: object) => void
    onFinish: () => void
  }
  function accept(options: VisitOptions, page: object) {
    options.onBeforeUpdate?.(page)
    options.onSuccess(page)
  }
  const router = {
    reload(options: VisitOptions) {
      options.onStart()
      visits.push('reload')
      resets.push(options.reset ?? [])
      if (!fail) accept(options, { props: { ...refreshed, page: 3, pageSize: 20, total, gridPager: total === 40 ? { refresh: '/admin/categories?filter.name=Office+supplies&page=2' } : undefined } })
      options.onFinish()
    },
    get(url: string, _: object, options: VisitOptions & { replace: boolean }) {
      options.onStart()
      visits.push({ url, replace: options.replace })
      accept(options, { props: { page: 2 } })
      options.onFinish()
    },
  } as unknown as Parameters<typeof createListActions>[0]
  return { router, visits, resets }
}

test('row actions use server capabilities and show validation errors without changing pages', async t => {
  const requests = mockBrowser(t, 422, { errors: { name: 'Supply a review title.' } })
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const action = { label: 'Approve', url: '/office/categories/41/actions/approve' }
  await actions.runAction(props, row, action)
  assert.equal(requests.length, 0)
  await actions.runAction(props, { ...row, rowActions: [action] }, action)
  assert.deepEqual(requests, [{ revision: '3' }])
  assert.deepEqual(visits, [])
  assert.equal(actions.getState().message, 'Supply a review title.')
})

const grant = { key: 'review', url: '/office/categories/41/actions/review' }
const reviewable = { ...row, recordActions: [grant] }
const locked = { ...row, id: '42', recordActions: [{ ...grant, disabled: 'Already reviewed.', disabledLabels: { ru: 'Уже проверено.' } }] }
const text = { key: 'note', label: 'Note', kind: 'text', read: true, create: true, required: false,
  nullable: false, update: false, filter: false }
const review: RecordAction = {
  key: 'review', label: 'Review', labels: { ru: 'Проверить' }, bulkUrl: '/office/categories/selected/review',
  form: {
    fields: [
      { ...text, key: 'reason', kind: 'select', required: true },
      { ...text, key: 'notify', kind: 'boolean' }, text,
    ],
    choices: { reason: [
      { value: 'custom', label: 'Custom', labels: { ru: 'Свой вариант' } },
      { value: 'standard', label: 'Standard' },
    ] },
    initialValues: { reason: 'custom' },
    rules: { note: { visibleWhen: { field: 'reason', equals: 'custom' }, requiredWhen: { field: 'reason', equals: 'custom' } } },
  },
}
const reviewPage = { ...props, recordActions: [review], rows: [reviewable, locked, row] }

test('record controls use per-row grants, including without CRUD edit, and localize status restrictions', () => {
  assert.deepEqual(selectableRows(reviewPage), [reviewable, locked])
  assert.deepEqual(recordActionControls(reviewPage.recordActions, row, 'en'), [])
  assert.deepEqual(recordActionControls([], reviewable, 'en'), [])
  assert.deepEqual(recordActionControls(reviewPage.recordActions, { ...reviewable, revision: undefined }, 'en'), [])
  assert.equal(recordActionControls(reviewPage.recordActions, locked, 'ru')[0].disabled, 'Уже проверено.')
  assert.equal(recordActionControls(reviewPage.recordActions, [locked], 'en')[0].disabled, 'Already reviewed.')
  const [control] = recordActionControls(reviewPage.recordActions, reviewable, 'en')
  assert.equal(control.url, grant.url)
  assert.equal(control.confirm, false)
  assert.deepEqual(actionPayload(control), { revision: '3' })
  assert.deepEqual(actionPayload(recordActionControls([{ ...review, danger: true }], reviewable, 'en')[0]),
    { revision: '3', confirmed: true })
  const target = { ...reviewable, deleteUrl: undefined }
  assert.deepEqual(rowActionGroups(props.resource, target, false, [control]),
    [{ overflow: true, actions: [], commands: [control] }])
  const primary = { ...control, action: { ...control.action, primary: true } }
  assert.deepEqual(rowActionGroups(props.resource, target, false, [primary]),
    [{ overflow: false, actions: [], commands: [primary] }])
  assert.deepEqual(rowActionGroups(props.resource, target, false, []), [])
  assert.deepEqual(rowActionGroups(props.resource, target, false, [primary, control]), [
    { overflow: false, actions: [], commands: [primary] },
    { overflow: true, actions: [], commands: [control] },
  ])
})

test('a later Load More batch adds actions for its authorized rows, then resets on mutation', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits, resets } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const description = { key: grant.key, label: 'Review' }
  const first = { ...row, id: '40', recordActions: [{ ...grant, description }] }
  const page = { ...props, recordActions: [{ key: 'other', label: 'Other' }], gridScroll: { data: [{ ...row, id: '39' }, first, reviewable] } }
  const catalog = actionCatalog(page)
  assert.deepEqual(catalog.map(item => item.key), ['other', 'review'])
  assert.deepEqual(recordActionControls(catalog, row, 'en'), [])
  assert.deepEqual(selectableRows(page), [])
  const [control] = recordActionControls(catalog, reviewable, 'en')
  assert.equal(control.label, 'Review')
  await actions.beginAction(page, control)
  assert.deepEqual(requests, [{ revision: row.revision }])
  assert.deepEqual(visits, ['reload'])
  assert.deepEqual(resets, [['gridScroll']])
  assert.equal(actions.getState().needsRefresh, false)
})

test('a refreshed detail reflects current actions and closes when the row leaves the page', () => {
  const changed = { ...locked, id: row.id, revision: '4' }
  assert.equal(viewedRecord({ rows: [changed] }, row.id), changed)
  assert.equal(viewedRecord({ gridScroll: { data: [changed] } }, row.id), changed)
  assert.equal(viewedRecord({ openRecord: changed, rows: [] }, row.id), changed)
  assert.equal(viewedRecord({ openRecord: locked, rows: [changed] }, row.id), changed)
  assert.equal(viewedRecord({ rows: [] }, row.id), null)
})

test('bulk form sends only the previewed versions, drops hidden values and does not retry conflicts', async t => {
  const requests = mockBrowser(t, 409, {})
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const [control] = recordActionControls(reviewPage.recordActions, reviewPage.rows, 'ru')
  assert.equal(control.url, review.bulkUrl)
  assert.equal(control.label, 'Проверить 1 из 3')
  assert.equal(control.disabled, undefined)
  await actions.beginAction(reviewPage, control)
  const fields = actionFields(actions.getState().actionForm!, 'ru')
  assert.equal(fields[0].choices?.[0]?.label, 'Свой вариант')
  assert.equal(fields[2].field.required, true)
  actions.changeActionField('note', 'Private')
  actions.changeActionField('reason', 'standard')
  assert.equal(actionFields(actions.getState().actionForm!, 'en').length, 2)
  await Promise.all([actions.submitAction(reviewPage), actions.submitAction(reviewPage)])
  assert.deepEqual(requests, [{ confirmed: true, records: [{ id: '41', revision: '3' }], values: { reason: 'standard', notify: false } }])
  assert.deepEqual(visits, ['reload'])
  assert.equal(actions.getState().actionForm, undefined)
  assert.equal(actions.getState().error, true)
})

test('the stock list updates only the submitted IDs and preserves the draft across a conflict', async t => {
  const requests = mockBrowser(t, 409, {})
  const changed = { ...reviewable, revision: '5' }
  const available = { ...reviewable, id: locked.id, revision: '7' }
  const removed = { ...reviewable, id: '43' }
  const { router, visits } = mockRouter(41, false, { ...reviewPage, rows: [available, changed] })
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const [control] = recordActionControls([review], [reviewable, locked, removed], 'en')
  await actions.beginAction(reviewPage, control)
  actions.changeActionField('note', 'Check again')
  await actions.submitAction(reviewPage)
  const draft = actions.getState().actionForm!
  assert.equal(draft.previousCount, 2)
  assert.equal(draft.values.note, 'Check again')
  assert.deepEqual(draft.control.records, [{ id: changed.id, revision: '5' }])
  assert.deepEqual(draft.control.skipped, [{}])
  assert.deepEqual(visits, ['reload'])
  assert.equal(requests.length, 1)
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests[1], { confirmed: true, records: draft.control.records, values: draft.values })
})

test('bulk actions without fields show the same review and never send an empty form', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const [control] = recordActionControls([{ ...review, form: undefined }], [reviewable, locked], 'en')
  await actions.beginAction(reviewPage, control)
  assert.deepEqual(requests, [])
  assert.deepEqual(actions.getState().actionForm?.control.skipped, [{ id: '42', reason: 'Already reviewed.' }])
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests, [{ confirmed: true, records: [{ id: '41', revision: '3' }] }])
  assert.equal(actions.getState().actionForm, undefined)
})

test('single action validation keeps user values, localizes field errors and resets on cancel', async t => {
  const requests = mockBrowser(t, 422, { errors: { note: 'Required.' }, errorCodes: { note: 'field_required' } })
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const [control] = recordActionControls(reviewPage.recordActions, reviewable, 'en')
  await actions.beginAction(reviewPage, control)
  actions.changeActionField('notify', true)
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests, [{ revision: '3', values: { reason: 'custom', notify: true } }])
  assert.deepEqual(visits, [])
  const draft = actions.getState().actionForm!
  assert.equal(draft.values.notify, true)
  assert.equal(actionFields(draft, 'ru')[2].error, 'Это поле обязательно.')
  actions.changeActionField('note', 'Done')
  assert.equal(actionFields(actions.getState().actionForm!, 'ru')[2].error, undefined)
  actions.cancelAction()
  await actions.beginAction(reviewPage, control)
  assert.deepEqual(actions.getState().actionForm?.values, { reason: 'custom', notify: false })
})

test('form-level action failures remain visible in the open dialog', async t => {
  const message = 'This category is locked for the current period.'
  mockBrowser(t, 422, { message: 'Check the submitted fields.', errors: { _form: message } })
  const { router } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const [control] = recordActionControls(reviewPage.recordActions, reviewable, 'en')
  await actions.beginAction(reviewPage, control)
  await actions.submitAction(reviewPage)
  assert.equal(actions.getState().actionForm?.message, message)
})

test('action fields can use object prototype names without inheriting values or errors', async t => {
  const requests = mockBrowser(t, 422, {
    errors: { constructor: 'Required.' }, errorCodes: { constructor: 'field_required' },
  })
  const actions = createListActions(mockRouter(41).router)
  t.after(actions.subscribe(() => {}))
  const action = { ...review, form: {
    ...review.form!,
    fields: [{ ...text, key: 'constructor' }, { ...text, key: 'toString' }, review.form!.fields[0], text],
    rules: { note: { visibleWhen: { field: 'constructor', equals: '' } } },
  } }
  const [control] = recordActionControls([action], reviewable, 'en')
  await actions.beginAction(reviewPage, control)
  const visible = () => actionFields(actions.getState().actionForm!, 'ru')
  assert.deepEqual(visible().map(({ field, value }) => [field.key, value]),
    [['constructor', undefined], ['toString', undefined], ['reason', 'custom'], ['note', undefined]])
  assert.equal(visible()[0].choices, undefined)
  assert.equal(visible()[2].choices?.[0].label, 'Свой вариант')
  actions.changeActionField('note', 'Draft')
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests, [{ revision: '3', values: { reason: 'custom', note: 'Draft' } }])
  assert.equal(visible()[0].error, 'Это поле обязательно.')
  assert.equal(visible()[1].error, undefined)
  actions.changeActionField('constructor', 'Widget')
  assert.equal(visible()[0].error, undefined)
  assert.equal(visible().length, 3)
  assert.deepEqual(actionPayload(control, actions.getState().actionForm),
    { revision: '3', values: { constructor: 'Widget', reason: 'custom' } })
})

test('clearing action integers and selections restores unset values while nullable inputs send null', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const actions = createListActions(mockRouter(41).router)
  t.after(actions.subscribe(() => {}))
  const quantity = { ...text, key: 'quantity', kind: 'integer' }
  const reason = { ...text, key: 'reason', kind: 'select' }
  const choices = [{ value: 'stock', label: 'Stock' }]
  const action = { ...review, form: {
    fields: [quantity, { ...quantity, key: 'limit', nullable: true }, reason, { ...reason, key: 'option', nullable: true }, text],
    choices: { reason: choices, option: choices },
    rules: { note: { visibleWhen: { field: 'quantity', equals: '0' }, requiredWhen: { field: 'reason', equals: 'stock' } } },
  } }
  const [control] = recordActionControls([action], reviewable, 'en')
  await actions.beginAction(reviewPage, control)
  const note = () => actionFields(actions.getState().actionForm!, 'en').find(({ field }) => field.key === 'note')?.field
  const number = (value: string) => entryValue('integer', { value } as HTMLInputElement)
  assert.equal(note()?.required, false)
  for (const key of ['quantity', 'limit']) actions.changeActionField(key, number('5'))
  for (const key of ['reason', 'option']) actions.changeActionField(key, 'stock')
  assert.equal(note(), undefined)
  for (const key of ['quantity', 'limit']) actions.changeActionField(key, number(''))
  assert.equal(note()?.required, true)
  for (const key of ['reason', 'option']) actions.changeActionField(key, null)
  assert.equal(note()?.required, false)
  assert.deepEqual(actions.getState().actionForm?.values, { limit: null, option: null })
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests, [{ revision: '3', values: { limit: null, option: null } }])
})

test('clearing a required integer leaves validation to create rules without supplying null or zero', async t => {
  const requests = mockBrowser(t, 422, { errors: { quantity: 'Required.', limit: 'Required.' } })
  const actions = createListActions(mockRouter(41).router)
  t.after(actions.subscribe(() => {}))
  const action = { ...review, form: {
    fields: [{ ...text, key: 'quantity', kind: 'integer', required: true }, { ...text, key: 'limit', kind: 'integer' }],
    rules: { limit: { requiredWhen: { field: 'quantity', equals: '0' } } },
  } }
  const [control] = recordActionControls([action], reviewable, 'en')
  await actions.beginAction(reviewPage, control)
  for (const key of ['quantity', 'limit']) {
    actions.changeActionField(key, '5')
    actions.changeActionField(key, null)
  }
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests, [{ revision: '3', values: {} }])
  assert.deepEqual(actionFields(actions.getState().actionForm!, 'en').map(({ field, error }) => [field.required, error]),
    [[true, 'Required.'], [true, 'Required.']])
})

test('badge labels use the current locale and unknown values fall back to normal cell rendering', () => {
  const field: Field = { ...text, badges: { active: { label: 'Active', labels: { ru: 'Активно' }, tone: 'success' } } }
  assert.deepEqual(fieldBadge(field, 'active', 'ru'), { label: 'Активно', tone: 'success' })
  assert.equal(fieldBadge(field, 'unknown', 'en'), undefined)
  assert.equal(fieldBadge(field, 'toString', 'en'), undefined)
})

test('badge filters localize choices, preserve unknown stored values and submit the original key', () => {
  const status: Field = { ...text, key: 'status', filter: true, badges: {
    open: { label: 'Open', labels: { ru: 'Открыт' }, tone: 'info' },
    closed: { label: 'Closed', tone: 'neutral' },
  } }
  const resource = { ...props.resource, fields: [status, { ...text, filter: true }], filters: [
    { key: 'status', label: 'Status', kind: 'text' }, { key: 'note', label: 'Note', kind: 'text' },
    { key: 'active', label: 'Active', kind: 'boolean' }, { key: 'search', label: 'Search', kind: 'search' },
  ] }
  const options = listFilters({ resource, filters: { status: 'legacy' } }, 'ru')
  assert.equal(options.length, 3)
  assert.deepEqual(options[0].choices, [
    { value: 'open', label: 'Открыт' }, { value: 'closed', label: 'Closed' }, { value: 'legacy', label: 'legacy' },
  ])
  assert.equal(options[1].choices, undefined)
  assert.deepEqual(options[2].choices, [{ value: 'true', label: 'Да' }, { value: 'false', label: 'Нет' }])
  const current = options[0].choices![0].value
  assert.equal(pageURL({ resource, filters: { status: current } }), '/admin/categories?filter.status=open')
  const [known] = listFilters({ resource, filters: { status: current } }, 'en')
  assert.equal(known.choices?.length, 2)
  assert.equal(known.choices?.[0].label, 'Open')
})

test('a no-op row action never claims a write if refreshing the list fails', async t => {
  mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(41, true)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const action = { label: 'Approve', url: '/office/categories/41/actions/approve' }
  await actions.runAction(props, { ...row, rowActions: [action] }, action)
  assert.deepEqual(visits, ['reload'])
  assert.equal(actions.getState().needsRefresh, true)
  assert.equal(actions.getState().message, 'Could not refresh the list.')
})

test('detail slots receive visible fields independently from index visibility', () => {
  const field = { kind: 'text', label: 'Name', read: true, create: false, update: false, required: false, nullable: false, filter: false }
  const data = recordDetailProps({ ...row, values: { ...row.values, count: 8, note: 'internal' } }, [
    { ...field, key: 'name', hideOnIndex: true },
    { ...field, key: 'count', hideOnDetail: true },
    { ...field, key: 'note', read: false },
  ])
  assert.deepEqual(data, { id: row.id, values: { name: row.values.name } })
  const resource = { ...props.resource, fields: [{ ...field, key: 'name', hideOnIndex: true }] }
  const conflict = { before: row, current: { ...row, values: { name: 'Detail only' } } }
  assert.deepEqual(recordChanges(resource, conflict), [])
})

test('deleting the last row of a page keeps filters on the new last page', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(40)
  const actions = createListActions(router)
  const unsubscribe = actions.subscribe(() => {})
  t.after(unsubscribe)

  await actions.remove(props, row)

  assert.deepEqual(requests, [{ revision: '3' }])
  assert.deepEqual(visits, ['reload', { url: '/admin/categories?filter.name=Office+supplies&page=2', replace: true }])
  assert.equal(actions.getState().needsRefresh, false)
  assert.equal(actions.getState().error, false)
})

test('a confirmed delete remains successful when refreshing the table fails', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(40, true)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))

  await actions.remove(props, row)

  assert.deepEqual(visits, ['reload'])
  assert.equal(actions.getState().needsRefresh, true)
  assert.equal(actions.getState().message, 'Record deleted. Could not refresh the list.')
  await actions.remove(props, row)
  assert.equal(requests.length, 1)
})

test('a host veto of the reload or last-page correction never strands a committed delete', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  for (const blocked of ['reload', 'get'] as const) {
    const { router } = mockRouter(40)
    router[blocked] = () => {}
    const actions = createListActions(router)
    t.after(actions.subscribe(() => {}))
    await actions.remove(props, row)
    assert.equal(actions.getState().busy, false)
    assert.equal(actions.getState().needsRefresh, true)
    assert.equal(actions.getState().message, 'Record deleted. Could not refresh the list.')
    await actions.remove(props, row)
  }
  assert.equal(requests.length, 2)
})

test('an unconfirmed delete blocks repeated writes until a successful refresh', async t => {
  const requests = mockBrowser(t, 500, {})
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  const unsubscribe = actions.subscribe(() => {})
  t.after(unsubscribe)

  await actions.remove(props, row)
  assert.equal(actions.getState().needsRefresh, true)
  await actions.remove(props, row)
  assert.equal(requests.length, 1)
  assert.deepEqual(visits, [])

  await actions.refresh(props)
  assert.equal(actions.getState().needsRefresh, false)
  assert.deepEqual(visits, ['reload'])
})

test('the history reload does not request the manual refresh notice over the open card', async t => {
  mockBrowser(t, 200, {})
  const { router } = mockRouter(41)
  const headers: Array<string | undefined> = []
  const reload = router.reload
  router.reload = options => {
    headers.push(options?.headers?.['X-Flint-Refresh'])
    reload(options)
  }
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  await actions.refresh(props, false)
  await actions.refresh(props)
  assert.deepEqual(headers, [undefined, '1'])
})

test('resource navigation keeps the selected order with or without filters', () => {
  const sort = { key: 'name', direction: 'descending' } as const
  assert.equal(pageURL({ ...props, sort }), '/admin/categories?sort=-name&filter.name=Office+supplies')
  assert.equal(pageURL({ resource: props.resource, sort }), '/admin/categories?sort=-name')
  assert.equal(pageURL({ resource: props.resource }), '/admin/categories')
})

test('bulk restore uses only explicit row IDs and versions and refreshes the trash page', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const trashed = { ...row, restoreUrl: '/admin/categories/41/restore' }
  const page = { ...props, bulkRestoreUrl: '/admin/categories/bulk-restore', rows: [trashed, row] }

  assert.deepEqual(selectableRows({ rows: page.rows }), [])
  assert.deepEqual(selectableRows(page), [trashed])
  await actions.restoreSelected(page, selectableRows(page))

  assert.deepEqual(requests, [{ records: [{ id: '41', revision: '3' }] }])
  assert.deepEqual(visits, ['reload'])
  assert.equal(actions.getState().needsRefresh, false)
})

test('bulk update sends only selected editable row IDs and revisions', async t => {
  const requests = mockBrowser(t, 200, { location: props.resource.url })
  const { router, visits } = mockRouter(41)
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const action = { url: '/admin/categories/bulk-update/activate', label: 'Activate selected' }
  const activePage = { ...props, bulkUpdates: [action], rows: [
    { ...row, editUrl: '/admin/categories/41/edit' }, { ...row, id: '42' },
  ] }

  const selected = selectableRows(activePage)
  assert.deepEqual(selected.map(item => item.id), ['41'])
  await actions.updateSelected(activePage, action, selected)
  assert.deepEqual(requests, [{ records: [{ id: '41', revision: '3' }] }])
  assert.deepEqual(visits, ['reload'])
})

test('row action placement keeps legacy defaults and never exposes missing row actions', () => {
  const resource = { ...props.resource, compactActions: true }
  const editable = { ...row, editUrl: '/admin/categories/41/edit' }
  assert.deepEqual(rowActionGroups(resource, editable, true), [
    { overflow: false, actions: ['view', 'edit'], commands: [] },
    { overflow: true, actions: ['delete'], commands: [] },
  ])
  assert.deepEqual(rowActionGroups({ ...resource, overflowActions: [] }, editable, true),
    [{ overflow: false, actions: ['view', 'edit', 'delete'], commands: [] }])
  const custom = { ...resource, overflowActions: ['view', 'edit', 'restore'] as const }
  const options = { ...custom, overflowActions: [...custom.overflowActions] }
  assert.deepEqual(rowActionGroups(options, editable, true), [
    { overflow: false, actions: ['delete'], commands: [] },
    { overflow: true, actions: ['view', 'edit'], commands: [] },
  ])
  assert.deepEqual(rowActionGroups(options, row, false), [{ overflow: false, actions: ['delete'], commands: [] }])
})

test('the stock single confirmation reopens with the new revision after a conflict', async t => {
  const requests = mockBrowser(t, 409, {})
  const plain = { ...review, form: undefined, danger: true }
  const { router } = mockRouter(41, false, {
    recordActions: [plain], rows: [{ ...reviewable, revision: '7' }],
  })
  const actions = createListActions(router)
  t.after(actions.subscribe(() => {}))
  const [control] = recordActionControls([plain], reviewable, 'en')
  await actions.beginAction(reviewPage, control)
  assert.equal(requests.length, 0)
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests, [{ revision: '3', confirmed: true }])
  const draft = actions.getState().actionForm!
  assert.equal(draft.previousCount, 1)
  assert.deepEqual(draft.control.records, [{ id: row.id, revision: '7' }])
  await actions.submitAction(reviewPage)
  assert.deepEqual(requests[1], { revision: '7', confirmed: true })
})
