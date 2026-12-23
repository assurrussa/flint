// Exercise the embedded clients with fixed, local Inertia responses. No app, network or saved credentials.
import fs from 'node:fs'
import { createRequire } from 'node:module'
import { join } from 'node:path'
const require = createRequire(new URL('../../examples/starter/web/package.json', import.meta.url))
const { chromium } = require('playwright')
const failures = []
const audit = process.env.FLINT_UX_ACCESSIBILITY === '1'
const auditResults = []
const axePath = audit && require.resolve('axe-core/axe.min.js')

async function checkAccessibility(page, name) {
  await page.addScriptTag({ path: axePath })
  const result = await page.evaluate(async () => {
    const summarize = rule => ({
      id: rule.id, impact: rule.impact, help: rule.helpUrl,
      nodes: rule.nodes.map(node => ({ target: node.target, reason: node.failureSummary })),
    })
    const { testEngine, violations, passes, incomplete } = await window.axe.run(document, {
      runOnly: { type: 'tag', values: ['wcag2a', 'wcag2aa', 'wcag21a', 'wcag21aa', 'wcag22aa', 'best-practice'] },
    })
    return {
      version: testEngine.version, passed: passes.length,
      review: incomplete.map(summarize),
      violations: violations.map(summarize),
    }
  })
  auditResults.push({ name, ...result })
  for (const violation of result.violations) failures.push([name, violation])

  // An overflow hint must also lead to a usable keyboard stop. A fitting
  // table should be skipped. Check after the parity snapshot to avoid scrolling it.
  const areas = page.locator('.datagrid-scroll:visible, .flint-table-wrap:visible')
  for (const area of await areas.all()) {
    const { horizontal, vertical, tabIndex } = await area.evaluate(el => ({
      horizontal: el.scrollWidth > el.clientWidth,
      vertical: el.scrollHeight > el.clientHeight,
      tabIndex: el.getAttribute('tabindex'),
    }))
    if (horizontal || vertical) {
      if (tabIndex !== '0') throw Error(name + ': overflow cannot be reached by keyboard')
    } else if (tabIndex !== null) throw Error(name + ': fitting table adds an unnecessary tab stop')
    if (horizontal) {
      await area.press('ArrowRight')
      await page.waitForFunction(el => el.scrollLeft > 0, await area.elementHandle(), { timeout: 3000 })
    }
  }
}

function reportAccessibility() {
  const manual = new Set(auditResults.flatMap(result => result.review.map(rule => rule.id)))
  console.log('axe-core', auditResults[0]?.version, 'checked', auditResults.length, 'screens. Review:', [...manual].sort().join(', '))
  if (process.env.FLINT_REPORT_DIR) {
    const dir = join(process.env.FLINT_REPORT_DIR, 'accessibility')
    fs.mkdirSync(dir, { recursive: true })
    const file = locale + (process.env.FLINT_UX_STATES === '1' ? '-states' : '-pages') + '.json'
    fs.writeFileSync(join(dir, file), JSON.stringify(auditResults.sort((a, b) => a.name.localeCompare(b.name)), null, 2) + '\n')
  }
}
const dist = process.env.FLINT_UX_DIST || 'ui/dist'
const captureOnly = process.env.FLINT_UX_CAPTURE_ONLY === '1'
const parity = process.env.FLINT_UX_PARITY === '1'
const layouts = new Map()
const locale = process.env.FLINT_UX_LOCALE || 'en'
if (!['en', 'ru'].includes(locale)) throw Error('Expected FLINT_UX_LOCALE to be en or ru')

function t(en, ru) {
  return locale === 'ru' ? ru : en
}

// Approximate desktop zoom by keeping the physical size and reducing the CSS viewport.
const zoom = Number(process.env.FLINT_UX_ZOOM || 1)
const isTouch = width => zoom === 1 && width <= 1024
if (zoom !== 1 && zoom !== 2) throw Error('Expected a zoom factor of 1 or 2')

const perms = ['access.manage', 'appearance.update']
const nav = [
  t('Home', 'Главная'),
  t('Products', 'Товары'),
  t('Sellers', 'Продавцы'),
  t('Stores', 'Магазины'),
  t('Orders', 'Заказы'),
  t('Product collections', 'Подборки товаров'),
  t('Demo messages', 'Демо-сообщения'),
  t('Files', 'Файлы'),
  t('Audit log', 'Журнал аудита'),
  t('Workflows', 'Сценарии'),
  t('Queues', 'Очереди'),
  t('UI Gallery', 'Галерея компонентов'),
  t('Administrators', 'Администраторы'),
  t('Roles', 'Роли'),
  t('Invite an administrator', 'Пригласить администратора'),
  t('Settings', 'Настройки'),
].map((title, i) => ({
  id: 'item' + i,
  title,
  url: i === 13 ? '/admin/access' : '/admin/p' + i,
  active: i === 13,
}))
function shared(theme) {
  return {
    locale,
    feedbackMessages: {},
    localeRevision: '1',
    locales: [
      { code: 'en', label: 'English', shortLabel: 'EN' },
      { code: 'ru', label: t('Russian', 'Русский'), shortLabel: 'RU' },
    ],
    localeUrl: '/admin/locale',
    themeUrl: '/admin/theme',
    profile: {
      name: t('Alexander Cunningham', 'Александр Константинопольский'),
      email: 'alexander@example.test',
      role: t('Owner', 'Владелец'),
      profileUrl: '/admin/settings/profile',
      settingsUrl: '/admin/settings',
      logoutUrl: '/admin/logout',
    },
    brand: { name: 'Flint Starter' },
    dashboardUrl: '/admin',
    appearance: {
      project: { palette: 'flint', fill: 'palette', start: '', end: '', revision: '1' },
      mode: theme,
      modeRevision: '1',
      canEditProject: true,
    },
    navigation: nav,
    searchItems: nav,
    breadcrumbs: [
      { title: t('Home', 'Главная'), url: '/admin' },
      { title: t('Access', 'Доступ') },
      { title: t('Roles', 'Роли') },
    ],
    operationCenter: { url: '/admin/operations', active: 1, unread: 0 },
    notificationCenter: {
      url: '/admin/notifications',
      summaryUrl: '/admin/notices/summary',
      itemsUrl: '/admin/notices/list',
      intervalSeconds: 60,
      unread: 3,
    },
    slots: {
      sidebar: [{ id: 'flint.sidebar' }],
      header: ['operations', 'search', 'locale', 'theme', 'profile', 'inbox'].map((x) => ({ id: 'flint.' + x })),
      breadcrumbs: [{ id: 'flint.breadcrumbs' }],
    },
    accessData: {
      writable: true,
      permissions: perms,
      registeredPermissions: perms,
      snapshot: {
        generation: '1',
        members: [],
        assignments: [],
        roles: [
          { id: 'administrator', name: t('Administrator', 'Администратор'), permissions: perms },
          { id: 'manager', name: t('Manager', 'Менеджер'), permissions: perms.slice(1) },
        ],
      },
    },
  }
}
async function spot(
  client = 'react',
  width = 390,
  component = 'Flint/Access',
  extra = {},
  theme = 'dark',
  guest = null,
  touch = isTouch(width),
  inboxState = '',
) {
  const p = await b.newPage({
    viewport: { width, height: zoom === 2 ? 450 : width < 700 ? 844 : 900 },
    deviceScaleFactor: zoom,
    isMobile: touch,
    hasTouch: touch,
    colorScheme: theme,
    reducedMotion: parity ? 'reduce' : 'no-preference',
    locale,
  })
  const root = join(dist, client)
  const { fixtureFlash: flash = {}, ...props } = { ...shared(theme), ...extra }
  const u = props.activeUrl || '/admin/access'
  const html =
    '<!doctype html><html lang="' + locale + '" data-palette="flint" data-theme-mode="' +
    props.appearance.mode +
    '"><head><title>Flint</title><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="flint-base-path" content="/admin"><meta name="csrf-token" content="fixture"><meta name="flint-guest-url" content="' +
    u +
    '"><link rel="stylesheet" href="/style.css"><script type=module src="/app.js"></script></head><body>' +
    (guest
      ? '<script type="application/json" id="flint-document-data">' + JSON.stringify(guest) + '</script>'
      : '') +
    '<div id="app"></div><script type="application/json" data-page="app">' +
    JSON.stringify({ component, props, url: u, version: 'fixture', flash }) +
    '</script></body></html>'
  if (locale === 'en' && /\p{Script=Cyrillic}/u.test(html)) throw Error('Untranslated fixture for ' + component)
  p.on('pageerror', (e) => failures.push([client, component, width, e.message]))
  await p.route('**/*', (route) => {
    const req = route.request()
    const path = new URL(req.url()).pathname.slice(1)
    if (req.isNavigationRequest()) return route.fulfill({ contentType: 'text/html', body: html })
    if (/^(app\.js|style\.css|assets\/[\w.-]+)$/.test(path) && fs.existsSync(join(root, path)))
      return route.fulfill({
        contentType: path.endsWith('.woff2') ? 'font/woff2' : path.endsWith('.css') ? 'text/css' : 'text/javascript',
        body: fs.readFileSync(join(root, path)),
      })
    if (path === 'admin/notices/list' && inboxState) {
      if (inboxState === 'pending') return // The page is closed after the loading state is inspected.
      if (inboxState === 'empty') return route.fulfill({ json: { unread: 0, readAllUrl: '/admin/all', items: [] } })
      return route.fulfill({ status: inboxState === 'denied' ? 403 : 500, json: {} })
    }
    return route.fulfill({
      json: {
        unread: 1,
        readAllUrl: '/admin/all',
        items: [
          {
            id: '1',
            kind: 'info',
            title: t('Product report ready', 'Готов отчёт по товарам'),
            message: t(
              'The product report is ready to download.',
              'Отчёт по товарам подготовлен и доступен для скачивания',
            ),
            createdAt: '2026-12-16T19:10:00Z',
            readUrl: '/admin/read',
          },
        ],
      },
    })
  })
  await p.goto('http://flint.test' + u)
  await p.waitForSelector('main, #app h1, body .auth-card', { timeout: 20000 })
  await p.evaluate(async () => {
    await document.fonts.ready
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
  })
  return p
}

// Check generated UI and form values as well as the fixture. Only the
// document language is checked for explicitly requested Russian examples.
async function capture(page, name) {
  const issue = await page.evaluate(expected => {
    if (document.documentElement.lang !== expected) return 'Wrong document language'
    if (expected !== 'en') return
    const values = [document.title, document.body.innerText]
    for (const control of document.querySelectorAll('input, textarea, select')) {
      values.push(control.placeholder || '', control.value)
    }
    const match = values.join('\n').match(/[^\n]*\p{Script=Cyrillic}[^\n]*/u)
    if (match) return 'Unexpected Cyrillic text in English UI: ' + match[0]
  }, locale)
  if (issue) throw Error(name + ': ' + issue)
  if (parity) await checkParity(page, name)
  if (output) await page.screenshot({ path: join(output, name + '.png'), animations: 'disabled' })
  if (audit) await checkAccessibility(page, name)
}

// Compare the rendered UI, leaving framework-specific wrappers and generated IDs out.
async function checkParity(page, name) {
  const key = name.slice(name.indexOf('-') + 1)
  const layout = await page.evaluate(() => {
    const controls = document.querySelectorAll(
      'main, h1, h2, h3, button, summary, a[href], input, select, textarea, [role="button"], .flint-money-preview, .flint-field-hint',
    )
    return [...controls].filter(el => el.checkVisibility() && el.offsetWidth > 1).map(el => {
      const { x, y, width, height } = el.getBoundingClientRect()
      const label = el.getAttribute('aria-label') || el.innerText || el.getAttribute('placeholder') || ''
      return {
        type: el.localName === 'input' ? el.type : el.localName,
        label: el.localName === 'main' ? '' : label.trim().replace(/\s+/g, ' '),
        disabled: el.matches(':disabled, [aria-disabled="true"]'),
        state: JSON.stringify([
          el.matches('input:checked'), el.getAttribute('aria-pressed'), el.getAttribute('aria-expanded'),
          el.selectedOptions && Array.from(el.selectedOptions, option => option.label),
        ]),
        rect: [x, y, width, height].map(Math.round),
      }
    })
  })
  if (name.startsWith('react-')) {
    layouts.set(key, layout)
    return
  }
  const expected = layouts.get(key)
  if (!expected) throw Error('Missing React screen: ' + key)
  layouts.delete(key)
  const i = layout.findIndex((el, index) => {
    const peer = expected[index]
    return !peer || peer.type !== el.type || peer.label !== el.label || peer.disabled !== el.disabled || peer.state !== el.state ||
      el.rect.some((value, n) => Math.abs(value - peer.rect[n]) > 1)
  })
  if (i >= 0 || layout.length !== expected.length) {
    const index = i >= 0 ? i : layout.length
    const diff = [key, index, expected[index], layout[index]]
    console.warn('React / Vue', JSON.stringify(diff))
    failures.push(diff)
  }
}

const pages = JSON.parse(fs.readFileSync(join(dist, 'react/flint-manifest.json'), 'utf8')).pages
const resources = nav.slice(1, 6)
const landing = '/admin/settings'
const when = '2026-12-16T19:10:00Z'
const sampleName = t('Sam Mitchell', 'Сергей Михайлов')
const sampleEmail = t('sam.mitchell@example.test', 's.mikhailov@example.test')
const settingsItems = [
  'locale',
  'theme',
  'display',
  'appearance',
  'Notifications',
  'MCP keys',
  'MCP clients',
  'Invite an administrator',
  'Recover invitation workflows',
].map((x, i) => ({
  id: 'f' + i,
  group: i < 3 ? 'interface' : i === 3 ? 'appearance' : 'security',
  title: x,
  component: i <= 3 ? 'flint.settings.' + x : undefined,
  url: i < 3 ? landing + '/interface' : landing + '/' + i,
  inertia: true,
  project: i >= 7,
}))
const fields = [
  ['id', t('ID', 'Номер')],
  ['title', t('Product name', 'Название товара')],
  ['status', t('Status', 'Статус')],
  ['price', t('Price', 'Цена')],
  ['seller', t('Seller', 'Продавец')],
  ['updated', t('Last updated', 'Дата изменения')],
  ['description', t('Description', 'Описание'), 'textarea'],
].map(([key, label, kind]) => ({
  key,
  label,
  kind: kind || 'text',
  read: true,
  create: key !== 'id',
  update: true,
  sortable: true,
  required: key === 'title',
  nullable: false,
  filter: false,
}))
const resource = {
  key: 'products',
  title: t('Products', 'Товары'),
  presentation: { grid: { views: [{ id: 'stock', name: t('Stock by seller', 'Остатки по продавцам') }] } },
  url: '/admin/products',
  fields,
  filters: [
    { key: 'search', label: t('Search products', 'Поиск по товарам'), kind: 'search' },
    { key: 'status', label: t('Status', 'Статус'), kind: 'text' },
    { key: 'seller', label: t('Seller', 'Продавец'), kind: 'text' },
  ],
  canCreate: true,
}
const rows = Array.from({ length: 12 }, (_, i) => ({
  id: String(i + 1),
  values: {
    id: String(i + 1),
    title: t('Desk lamp #', 'Настольная лампа №') + (i + 1),
    status: t('Active', 'Активен'),
    price: t('$149.99', '14 999 ₽'),
    seller: t('Beacon Lighting', 'Студия света'),
    updated: t('December 12', '12 декабря'),
    description: t('In stock', 'В наличии'),
  },
  editUrl: '/admin/products/1/edit',
  deleteUrl: '/admin/products/1',
}))
const list = {
  resource,
  rows,
  filters: { status: rows[0].values.status, seller: rows[0].values.seller, search: t('lamp', 'лампа') },
  page: 1,
  pageSize: 25,
  total: 12,
  exportUrl: '/admin/export',
  exportFormats: ['csv', 'xlsx'],
  exportMaxSelected: 100,
  exportFields: ['title', 'price'],
  bulkTrashUrl: '/admin/trash',
  importPreviewUrl: '/admin/preview',
  importFormats: ['csv', 'xlsx'],
}
const clientDemo = {
  canIssue: true,
  issueUrl: '/admin/issue',
  pageSize: 20,
  back: landing,
  backLabel: 'Back to settings',
}
const resOptions = [
  {
    key: 'products',
    list: ['title', 'price', 'seller'],
    detail: ['title', 'price', 'seller'],
    proposeUpdate: ['price'],
  },
]
const guest = {
  screen: 'login',
  language: locale,
  brand: 'Flint Starter',
  labels: {},
  view: {
    title: t('Sign in to your account', 'Вход в панель'),
    utilities: { english: '#en', russian: '#ru', theme: '#theme', themeLabel: t('Theme', 'Тема') },
    forms: [
      {
        action: '/auth',
        variant: 'login',
        fields: [
          { name: 'email', type: 'email', label: t('Email', 'Почта') },
          { name: 'password', type: 'password', label: t('Password', 'Пароль') },
        ],
        hidden: {},
        submit: t('Sign in', 'Войти'),
        remember: t('Remember me', 'Запомнить меня'),
        forgot: { label: t('Forgot your password?', 'Забыли пароль?'), url: '/forgot' },
      },
    ],
    links: [],
    codes: [],
  },
}
const job = {
  title: { text: t('Default queue', 'Основная очередь') },
  description: 'Queued tasks',
  columns: ['Job ID', 'Task', 'Status', 'Eligible from', 'Attempts', 'Workflow', 'Actions'],
  rows: [
    [
      { text: '12345' },
      { text: 'workflow.wake' },
      { text: t('Pending', 'Ожидание'), tone: 'warning' },
      { time: when, localTime: true },
      { text: '1' },
      { text: t('Administrator invitation', 'Приглашение администратора') },
      { text: t('Delete', 'Удалить'), remove: { url: '/admin/jobs', confirmation: 'test' } },
    ],
  ],
}
const data = {
  // These pages use the shared shell or private guest document data alone.
  Access: {},
  Guest: {},
  Notifications: {},
  Root: {},
  'Settings/Appearance': {},
  UIGallery: {},
  Analytics: {
    analytics: {
      sites: [{ label: 'travel.example', url: '/admin/analytics?site=a', active: true }, { label: 'trips.example', url: '/admin/analytics?site=b' }],
      sources: [{ label: 'GA4', url: '/admin/analytics', active: true }, { label: 'Search Console', url: '/admin/analytics?source=search' }],
      settings: '/admin/analytics/connections',
      site: 'travel.example', days: 7, periods: [{ days: 7, url: '/admin/analytics?days=7' }],
      start: '2026-06-01', end: '2026-06-07', zone: 'Europe/London',
      synced: '2026-06-07T17:05:00Z', status: 'ready',
      report: {
        activeUsers: 1750, views: 8600,
        daily: Array.from({ length: 7 }, (_, i) => ({ date: '2026-06-0' + (i + 1), views: 800 + i * 143, activeUsers: 300 + i * 12 })),
        pages: [{ label: '/explore/destinations/europe/northern-coast', value: 5750 }],
        sessionSources: [{ label: 'google', value: 950 }], referrers: [], events: [], countries: [], browsers: [], operatingSystems: [],
      },
    },
  },
  'Access/AdministratorGrid': {
    ...list,
    resource: {
      ...resource,
      title: t('Administrators', 'Администраторы'),
      fields: [
        { ...fields[0] },
        { ...fields[1], label: t('Name', 'Имя') },
        { ...fields[2], label: t('Access', 'Доступ') },
        { ...fields[3], key: 'email', label: t('Email', 'Почта') },
      ],
      canCreate: false,
    },
    rows: [{ id: '1', values: { id: '1', title: sampleName, status: t('Owner', 'Владелец'), email: sampleEmail } }],
    filters: {},
    total: 1,
  },
  'Access/Administrators': {
    administrators: [
      { id: '1', email: sampleEmail, displayName: sampleName, member: true, owner: true, roles: [] },
    ],
  },
  AuditLog: {
    audit: {
      database: 'main',
      databases: [
        { key: 'main', label: t('Default', 'Основная') },
        { key: 'biz', label: t('Catalog', 'Каталог') },
      ],
      url: '/admin/audit',
      entries: [
        {
          id: '1',
          actor: t('Operator', 'Оператор'),
          kind: 'update',
          resource: 'products',
          recordId: '32',
          outcome: 'success',
          source: 'ui',
          createdAt: when,
        },
      ],
    },
  },
  Dashboard: {
    resources,
    appearanceSettingsUrl: landing + '/appearance',
    dashboardWidgets: [
      { key: 'metric', title: t('Total products', 'Товаров'), kind: 'metric', span: 4, value: '256' },
      {
        key: 'dis',
        title: t('Product status', 'Статусы'),
        kind: 'distribution',
        span: 4,
        items: [
          { label: t('Active', 'Активные'), value: 250 },
          { label: t('Archived', 'В архиве'), value: 6 },
        ],
      },
      {
        key: 'actions',
        title: t('Quick actions', 'Быстрые действия'),
        kind: 'actions',
        span: 4,
        items: [{ label: t('Add product', 'Создать товар'), url: '/admin/products/new', value: 0 }],
      },
    ],
  },
  Error: { error: { status: 403, requestId: 'aed533131e909453a702fb7850586ae92' } },
  Form: {
    form: {
      title: t('Edit post', 'Редактировать публикацию'),
      back: { title: t('My posts', 'Мои публикации'), url: '/admin/posts' },
      method: 'PATCH', url: '/admin/posts/1', submit: t('Save changes', 'Сохранить изменения'),
      fields: [
        { key: 'title', label: t('Title', 'Заголовок'), kind: 'text' },
        { key: 'body', label: t('Body', 'Текст'), kind: 'textarea' },
        { key: 'public', label: t('Published', 'Опубликовано'), kind: 'checkbox' },
        { key: 'author', label: t('Author', 'Автор'), kind: 'text', readOnly: true },
        { key: 'contact', label: t('Email', 'Почта'), kind: 'text', inputType: 'email', hint: t('Used for review only.', 'Только для рецензирования.') },
        { key: 'fee', label: t('Fee', 'Гонорар'), kind: 'text', inputType: 'number' },
        { key: 'day', label: t('Review date', 'Дата рецензии'), kind: 'text', inputType: 'date' },
        { key: 'at', label: t('Review time', 'Время рецензии'), kind: 'text', inputType: 'time' },
      ],
      values: { title: sampleName, body: t('A day at the coast.', 'День на побережье.'), revision: '1',
        author: 'Alex', contact: 'editor@example.test', fee: '12.50', day: '2027-01-15', at: '09:15:30' },
    },
  },
  Grid: {
    grid: {
      title: t('My posts', 'Мои публикации'), emptyLabel: t('No posts yet.', 'Публикаций пока нет.'),
      searchable: true, pageSizes: [20, 50, 100],
      filters: [{ key: 'edited', label: t('Edited', 'Изменялась'), kind: 'select', choices: [
        { value: 'true', label: 'Yes' }, { value: 'false', label: 'No' },
      ] }],
      selection: { url: '/admin/posts?filter.edited=false', filters: { edited: 'false' }, pageSize: 20 },
      columns: [{ key: 'title', sortable: true, label: t('Title', 'Заголовок') }],
      links: [
        { key: 'new', label: t('New post', 'Новая публикация'), url: '/admin/posts/create' },
        { key: 'trash', label: t('Trash', 'Корзина'), url: '/admin/posts?trash=1' },
      ],
      rows: [{ id: '1', values: { title: sampleName }, actions: [
        { key: 'edit', label: t('Edit', 'Изменить'), url: '/admin/posts/1/edit' },
        { key: 'delete', label: t('Move to trash', 'В корзину'), url: '/admin/posts/1', method: 'DELETE' },
      ] }],
    },
  },
  Info: {
    info: {
      title: t('Data validation', 'Проверка данных'),
      body: t('The request was processed successfully.', 'Запрос успешно обработан.'),
      back: nav[0],
    },
  },
  'MCP/Proposals': { mcpProposals: { items: [], back: landing } },
  'Monitor/QueueJobs': { monitor: job },
  'Monitor/Queues': {
    monitor: {
      ...job,
      title: { text: t('Queues', 'Очереди') },
      columns: [t('Queue', 'Очередь'), t('Status', 'Статус'), t('Start time', 'Время запуска')],
      rows: [[
        { text: t('Default', 'Основная'), url: '/admin/jobs' },
        { text: t('Active', 'Активна'), tone: 'success' },
        { time: when },
      ]],
    },
  },
  'Monitor/Workflows': {
    monitor: {
      ...job,
      title: { text: t('Workflows', 'Сценарии') },
      columns: [t('Workflow', 'Сценарий'), t('Status', 'Статус'), t('Created', 'Дата создания')],
      rows: [[
        { text: t('Administrator invitation', 'Приглашение администратора') },
        { text: t('Waiting', 'В ожидании'), tone: 'warning' },
        { time: when },
      ]],
    },
  },
  Operations: {
    operations: {
      url: '/admin/operations',
      active: 0,
      unread: 0,
      items: [
        {
          id: '73',
          kind: 'export',
          status: 'ready',
          resource: 'products',
          title: t('Products', 'Товары'),
          format: 'xlsx',
          processed: 120,
          rows: 120,
          skipped: 0,
          attempt: 1,
          createdAt: when,
          unread: true,
          downloadUrl: '/admin/download',
        },
      ],
    },
  },
  'Resources/Form': {
    resource: {
      ...resource,
      fields: fields.map(field => field.key === 'price' ? { ...field, kind: 'integer', currency: 'USD' } : field),
    },
    mode: 'create',
    backUrl: resource.url,
    submitUrl: resource.url,
    initialValues: { ...rows[0].values, price: 14999 },
  },
  'Resources/Index': list,
  'Resources/Show': {
    resource: { ...resource, presentation: { ...resource.presentation, view: 'page' } },
    record: { ...rows[0], viewUrl: `${resource.url}/${rows[0].id}/view` },
    backUrl: resource.url,
  },
  'Settings/AdminInvitations': {
    invitationSettings: {
      recovery: false,
      action: landing + '/7',
      rowAction: landing + '/invite',
      back: '/admin/administrators',
      backLabel: 'Back to administrators',
      rows: [],
    },
  },
  'Settings/Index': { settingsSection: 'interface' },
  'Settings/MCPClients': {
    mcpClients: {
      ...clientDemo,
      resourceUrl: '/admin/mcp',
      clients: [{ id: '1', name: t('Inventory', 'Склад'), revision: '1', resources: resOptions }],
      grants: [],
    },
  },
  'Settings/MCPKeys': { mcpKeys: { ...clientDemo, keys: [], resources: resOptions } },
  'Settings/Notifications': {
    notificationPreferences: {
      action: landing + '/4',
      back: landing,
      rows: [
        {
          id: 'notice',
          title: t('Order created', 'Заказ создан'),
          required: true,
          options: [{ value: 'mail', label: t('Email', 'Электронная почта'), selected: true }],
        },
      ],
    },
  },
  'Settings/Profile': {
    profileForm: {
      url: landing + '/profile',
      fields: [{ key: 'name', value: t('Sam', 'Сергей'), label: t('Display name', 'Отображаемое имя'), required: true }],
    },
  },
  'Settings/Security': {
    accountSecurity: {
      action: '/admin/account',
      sections: [
        {
          id: 'pass',
          title: t('Change password', 'Изменить пароль'),
          inputs: [
            { name: 'password', label: t('New password', 'Новый пароль'), type: 'password', min: 12 },
            { name: 'confirm', label: t('Repeat password', 'Повторите пароль'), type: 'password' },
          ],
          buttons: [{ action: 'change', label: t('Change password', 'Изменить пароль') }],
        },
      ],
    },
  },
  ModelFields: {
    activeUrl: '/admin/developer/fields/invoices',
    fixtureFlash: {
      flintModelFields: {
        choices: [{ key: 'invoices', url: '/admin/developer/fields/invoices' }],
        report: {
          ok: false, resource: 'invoices', model: 'models.Invoice',
          fields: [
            { key: 'title', kind: 'text', model: 'models.Invoice', goField: 'Title', goType: 'string',
              table: 'invoices', column: 'subject', source: 'field', status: 'found' },
            { key: 'seller.company', kind: 'text', model: 'models.Seller', goField: 'DisplayName', goType: 'string',
              table: 'sellers', column: 'company', source: 'related', relation: 'belongs_to', target: 'models.Seller', status: 'missing' },
            { key: 'amount', kind: 'decimal', model: 'models.Invoice', goField: 'Amount', goType: 'numeric.Decimal',
              table: 'invoices', column: 'amount', source: 'field', status: 'unverifiable' },
          ],
        },
      },
    },
  },
  StaffProfiles: {
    title: t('Staff', 'Сотрудники'),
    listUrl: '/admin/staff',
    fields: [{ key: 'name', label: t('Name', 'Имя') }],
    staff: {
      items: [{ id: '1', name: sampleName, subtitle: sampleEmail, editable: true }],
      page: 1,
      pageSize: 20,
      total: 1,
    },
  },
}
for (const page of pages) {
  if (!Object.hasOwn(data, page.slice(6))) throw Error('Missing UI fixture for ' + page)
}
async function view(c, w, key, theme = 'dark', overrides = {}, inboxState = '') {
  const page = key
  const name = page.slice(6)
  const settings = name.startsWith('Settings/')
  const extra = {
    ...data[name],
    headerLinks: [{ id: 'catalog', label: t('Catalog', 'Каталог'), icon: 'folder', url: '/admin/catalog' }],
    navigation: nav.map((entry, i) => ({
      ...entry,
      active: i === (settings ? 15 : name === 'Access' ? 13 : name.startsWith('Resources') ? 1 : 0),
    })),
    settingsItems,
    profile: { ...shared(theme).profile, accountUrl: '/admin/account', securityUrl: '/admin/security' },
    workspace: { url: '/admin/workspace', scope: '1', entries: {}, dashboardWidths: true },
    breadcrumbs:
      name === 'Access'
        ? shared(theme).breadcrumbs
        : [
            { title: t('Home', 'Главная'), url: '/admin' },
            ...(settings ? [{ title: t('Settings', 'Настройки'), url: landing }] : []),
            {
              title: settings ? t('Preferences', 'Параметры')
                : name.startsWith('Resources') ? resource.title : t('Section', 'Раздел'),
            },
          ],
    ...overrides,
  }
  const documentData = name === 'Guest' ? { ...guest, mode: extra.appearance?.mode ?? theme } : null
  return spot(c, w, page, extra, theme, documentData, undefined, inboxState)
}

// These scenarios exercise only UI states. A host must still check permissions
// on every request, including direct URLs and requests made outside the panel.
function states() {
  const access = shared('light').accessData
  return [
    ['Resources/Form', 'wizard', {
      resource: { ...resource, presentation: { createLayout: { size: 'md', tabs: [
        { key: 'product', title: t('Product', 'Товар'), fields: ['title', 'status', 'price'] },
        { key: 'details', title: t('Details', 'Подробности'), fields: ['seller', 'updated', 'description'] },
      ] } } },
      wizard: { checkUrl: resource.url + '/create/wizard/check' },
    }, '.flint-wizard-progress [aria-current="step"]'],
    ['Resources/Index', 'empty', { rows: [], total: 0, filters: {} }, '.datagrid-empty'],
    ['Grid', 'empty', { grid: { ...data.Grid.grid, rows: [] } }, '.datagrid-empty', '.flint-list-action'],
    ['Grid', 'readonly', { grid: { ...data.Grid.grid, links: [], rows: [{ id: '1', values: { title: sampleName } }] } },
      '.flint-standalone-grid', '.flint-list-action, main a[href$="/create"]'],
    ['Resources/Index', 'readonly', {
      resource: { ...resource, canCreate: false },
      rows: rows.map(({ id, values }) => ({ id, values })),
      bulkTrashUrl: undefined, importPreviewUrl: undefined, exportUrl: undefined,
    }, '.datagrid-table', 'main a[href$="/create"], main a[href$="/edit"], main .flint-list-bulk'],
    ['Access/AdministratorGrid', 'empty', { rows: [], total: 0 }, '.datagrid-empty'],
    ['Access/Administrators', 'empty', { administrators: [] }],
    ['Access', 'readonly', { accessData: { ...access, writable: false } }],
    ['Dashboard', 'empty', { dashboardWidgets: [], resources: [] }],
    ['AuditLog', 'empty', { audit: { ...data.AuditLog.audit, entries: [] } }, '.datagrid-empty'],
    ...['Monitor/Queues', 'Monitor/QueueJobs', 'Monitor/Workflows'].map(name =>
      [name, 'empty', { monitor: { ...data[name].monitor, rows: [] } }]),
    ['Operations', 'empty', { operations: { ...data.Operations.operations, items: [] } }],
    ['StaffProfiles', 'empty', { staff: { ...data.StaffProfiles.staff, items: [], total: 0 } }],
    ['Settings/MCPClients', 'readonly', { mcpClients: { ...data['Settings/MCPClients'].mcpClients, canIssue: false } }],
    ['Settings/MCPKeys', 'readonly', { mcpKeys: { ...data['Settings/MCPKeys'].mcpKeys, canIssue: false } }],
    ['Error', 'unavailable', { error: { status: 500, requestId: 'fixture-only' } }],
    ['Notifications', 'pending', {}, '.flint-inbox-history [aria-busy="true"] [role="status"]'],
    ['Notifications', 'empty', {}, '.flint-inbox-history [aria-busy="false"] [role="status"]'],
    ['Notifications', 'failed', {}, '.flint-inbox-history .flint-inbox-feed [role="alert"]'],
    ['Notifications', 'denied', {}, '.flint-inbox-history > [role="alert"]', '.flint-inbox-history .flint-inbox-feed'],
  ]
}

async function checkStates(client, width, theme, extras) {
  const matched = states().filter(([name]) => selected.includes('Flint/' + name))
  for (let i = 0; i < matched.length; i += concurrency) {
    await Promise.all(matched.slice(i, i + concurrency).map(async ([name, state, patch, visible, absent]) => {
      const page = 'Flint/' + name
      const p = await view(client, width, page, theme, { ...extras, ...patch }, name === 'Notifications' ? state : '')
      try {
        if (visible) await p.locator(visible).first().waitFor({ state: 'visible', timeout: 4000 })
        if (absent && await p.locator(absent).count()) throw Error('Unexpected controls: ' + absent)
        if (await p.evaluate(() => document.documentElement.scrollWidth > innerWidth)) throw Error('Page overflow')
        await capture(p, [client, width, page.replaceAll('/', '-'), state].join('-'))
        tested++
      } catch (error) {
        failures.push([client, page, state, width, error.message])
      } finally {
        await p.close()
      }
    }))
  }
}

const widths = [...new Set((process.env.FLINT_UX_WIDTHS || '320,360,390,430,768,1024,1280,1440,1920,2560')
  .split(',')
  .map(width => Math.floor(Number(width) / zoom)))]
const concurrency = Number(process.env.FLINT_UX_CONCURRENCY || (process.env.FLINT_TEST_SERIAL === '1' ? 1 : 6))
if (!Number.isInteger(concurrency) || concurrency < 1) throw Error('Invalid concurrency')
if (!widths.length || widths.some(w => !Number.isInteger(w) || w < 1)) throw Error('Invalid widths')
const selected = pages.filter((page) => new RegExp(process.env.FLINT_UX_PAGES || '.').test(page))
if (!selected.length) throw Error('No pages matched')
const output = process.env.FLINT_UX_OUTPUT
if (output) fs.mkdirSync(output, { recursive: true })
const b = await chromium.launch()
let tested = 0
try {
  for (const client of ['react', 'vue']) {
    const manifest = JSON.parse(fs.readFileSync(join(dist, client, 'flint-manifest.json'), 'utf8'))
    if (JSON.stringify(manifest.pages) !== JSON.stringify(pages)) throw Error('Page manifests differ')
    for (const width of widths) {
      const variant = widths.indexOf(width) + (parity || client === 'react' ? 0 : 1)
      const theme = variant % 2 ? 'light' : 'dark'
      const appearance = shared(theme).appearance
      if (variant % 3 === 2) appearance.mode = 'system'
      if (variant % 4 === 3)
        Object.assign(appearance.project, { fill: 'gradient', start: '#147e6e', end: '#1942ad' })
      const extras = {
        appearance,
        workspace: {
          url: '/admin/workspace',
          scope: '1',
          dashboardWidths: true,
          entries: {
            display: {
              revision: '1',
              value: {
                density: ['standard', 'compact', 'spacious'][variant % 3],
                textSize: ['standard', 'small', 'large'][variant % 3],
              },
            },
          },
        },
      }
      if (process.env.FLINT_UX_STATES === '1') {
        await checkStates(client, width, theme, extras)
        continue
      }
      for (let i = 0; i < selected.length; i += concurrency) {
        await Promise.all(
          selected.slice(i, i + concurrency).map(async (page) => {
            const p = await view(client, width, page, theme, extras)
            try {
              const metric = await p.evaluate(() => {
                const rect = (e) => e.getBoundingClientRect()
                const actions = [...document.querySelectorAll('.flint-topbar :is(a,summary,button)')]
                  .filter((e) => e.checkVisibility() && rect(e).width > 1)
                  .map(rect)
                  .sort((a, b) => a.left - b.left)
                const targetSize = box => box.width >= 43.5 && box.height >= 43.5
                const smallTargets = [...document.querySelectorAll(
                  'button, summary, a[href], select, input:not([type="hidden"]), [role="button"]',
                )].filter(el => {
                  if (!el.checkVisibility() || el.matches(':disabled')) return false
                  const box = rect(el)
                  if (!box.width || !box.height || targetSize(box)) return false
                  // A label can provide the touch area for a small checkbox.
                  return !Array.from(el.labels || []).some(label => targetSize(rect(label)))
                }).map(el => el.getAttribute('aria-label') || el.className || el.tagName)
                const first = document.querySelector('main tbody tr')
                const toolbar = document.querySelector('.flint-list-toolbar')
                const rows = toolbar && new Set([...toolbar.children]
                  .filter(e => e.checkVisibility() && rect(e).width > 1)
                  .map(e => Math.round((rect(e).top + rect(e).bottom) / 2 / 10))).size
                return {
                  pageWidth: document.documentElement.scrollWidth,
                  toolbarRows: rows,
                  smallTargets,
                  overlap: actions.some(
                    (box, i) => i && box.left < actions[i - 1].right - 1 && box.top < actions[i - 1].bottom,
                  ),
                  firstRow: first && Math.round(rect(first).top),
                }
              })
              if (process.env.FLINT_UX_METRICS === '1') console.log(client, width, page, JSON.stringify(metric))
              if (
                metric.pageWidth > width ||
                metric.overlap ||
                (isTouch(width) && metric.smallTargets.length > 0) ||
                (zoom === 1 && page === 'Flint/Resources/Index' && [320, 390].includes(width) &&
                  (!metric.firstRow || metric.firstRow > 800 || !metric.toolbarRows || metric.toolbarRows > 2 ||
                    (locale === 'en' && variant % 3 === 0 && metric.firstRow > 430)))
              ) {
                console.warn(client, width, page, JSON.stringify(metric))
                if (process.env.FLINT_UX_STRICT === '1') failures.push([client, page, width, metric])
              }
              await capture(p, [client, width, page.replaceAll('/', '-')].join('-'))
              if (page === 'Flint/Form') {
                const checkbox = p.locator('.flint-standalone-form label.flint-checkbox')
                const spacing = await checkbox.evaluate(label => getComputedStyle(label).marginBlockEnd)
                if (spacing !== '0px') throw Error(client + ' adds a second gap under the checkbox: ' + spacing)
              }
              if (page === 'Flint/AuditLog' && width === 390 && !captureOnly) {
                const database = p.locator('#audit-database')
                await database.selectOption('biz')
                await p.locator('.flint-audit-filters button[aria-expanded]').click()
                await p.locator('#audit-actor').fill('invalid')
                await p.locator('.flint-audit-filters button[type="submit"]').click()
                await p.locator('#audit-error').waitFor({ state: 'visible', timeout: 3000 })
                if (await database.inputValue() !== 'biz') throw Error(client + ' lost the selected journal')
              }
              tested++
            } finally {
              await p.close()
            }
          }),
        )
      }
    }
  }
} finally {
  await b.close()
}
if (audit) reportAccessibility()
console.log('Rendered', tested, 'screens')
if (layouts.size) throw Error('Missing Vue screens: ' + [...layouts.keys()].join(', '))
if (failures.length) throw Error(JSON.stringify(failures))
if (!tested) throw Error('No matching states for the selected pages')
