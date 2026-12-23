import { expect, test } from '@playwright/test';
import { fulfillModified, signIn } from './support.js';

test('styles dashboard actions and separates the wrapped return link', async ({ page }, info) => {
  await page.setViewportSize({ width: 1050, height: 900 });
  await page.emulateMedia({ colorScheme: info.project.name === 'vue' ? 'dark' : 'light' });
  await signIn(page);
  await page.goto('/admin');
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  try {
    const home = page.locator('#flint-sidebar').getByRole('link', { name: 'Вернуться в приложение' });
    await expect(home).toBeVisible();
    const spacing = await home.evaluate(el => {
      const section = el.parentElement;
      const border = Number.parseFloat(getComputedStyle(section).borderTopWidth);
      return el.getBoundingClientRect().top - (section.getBoundingClientRect().top + border);
    });
    expect(spacing).toBeGreaterThan(2);
    const arrange = page.locator('.flint-widget-editor summary');
    const appearance = page.locator('.flint-dashboard-overview .flint-heading .flint-button');
    const quick = page.locator('.flint-widget[data-kind="actions"] a').first();
    for (const control of [arrange, appearance, quick]) {
      await expect(control).toBeVisible();
      await expect(control.locator('svg')).toHaveCount(1);
      expect(await control.locator('svg').evaluate(el => el.getBoundingClientRect().height)).toBeLessThan(32);
    }
    await expect(arrange).toHaveClass(/flint-button-secondary/);
    await expect(appearance).toHaveClass(/flint-button-secondary/);
    await page.screenshot({ path: info.outputPath('dashboard.png'), fullPage: true, animations: 'disabled' });
    await arrange.focus();
    await arrange.press('Enter');
    await expect(page.locator('.flint-widget-editor')).toHaveAttribute('open', '');
  } finally {
    // The next browser context signs in to the same account.
    await page.locator('.flint-locale summary').click();
    await page.getByRole('button', { name: 'English', exact: true }).click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.locator('.flint-locale')).toHaveAttribute('aria-busy', 'false');
  }
});

test('record search distinguishes pending, empty and unavailable responses', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  const pending = Promise.withResolvers();
  await page.route('**/navigation/records?q=*', async route => {
    if (new URL(route.request().url()).searchParams.get('q') === 'missing-lamp') {
      await pending.promise;
      return route.fulfill({ json: { items: [] } });
    }
    return route.fulfill({ status: 503 });
  });
  await page.getByRole('button', { name: 'Search administration' }).click();
  const search = page.getByRole('dialog', { name: 'Search administration' });
  const input = search.getByRole('combobox', { name: 'Search pages and records' });
  const results = search.getByRole('listbox');
  const message = search.getByRole('status');
  try {
    const started = page.waitForRequest('**/navigation/records?q=missing-lamp');
    await input.fill('missing-lamp');
    await started;
    await expect(message).toHaveText('Searching records…');
    await expect(results).toHaveAttribute('aria-busy', 'true');
  } finally {
    pending.resolve();
  }
  await expect(message).toHaveText('No matching pages or records.');
  await expect(results).toHaveAttribute('aria-busy', 'false');
  await input.fill('Demo products');
  await expect(message).toHaveText('Record search unavailable.');
  await expect(search.getByRole('option', { name: /Demo products/ })).toBeVisible();
});

async function workspaceSaved(page, key) {
  const saved = await page.waitForResponse(response => response.url().endsWith('/settings/workspace') &&
    response.request().method() === 'POST' && response.request().postDataJSON().key === key);
  expect(saved.status()).toBe(200);
  return saved;
}

test('pins permitted menu links and opens authorized search results and recent records', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
  // Reopening the most recent record intentionally skips the write we assert below.
  await writeLayout(page, { favoriteIDs: [], recent: [] }, 'navigation');
  const nav = page.locator('#flint-sidebar nav');
  const favorite = nav.getByRole('group', { name: 'Favorites' });
  await nav.getByRole('button', { name: 'Pin Demo products', exact: true }).click();
  await expect(favorite.getByRole('link', { name: 'Demo products' })).toBeVisible();
  await page.reload();
  await favorite.getByRole('button', { name: 'Unpin Demo products', exact: true }).click();
  await expect(favorite).toHaveCount(0);
  await page.keyboard.press('Control+k');
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox').fill('DEMO-LAMP');
  const found = search.getByRole('option', { name: /Signal Lamp/ });
  await expect(found).toBeVisible();
  const saved = workspaceSaved(page, 'navigation');
  await found.click();
  await expect(page.locator('.flint-record-detail[open]')).toContainText('Signal Lamp');
  await saved;
  await page.keyboard.press('Escape');
  await page.goto('/admin');
  const recent = Promise.withResolvers();
  await page.route('**/navigation/records', async route => {
    await recent.promise;
    await route.continue();
  }, { times: 1 });
  await page.getByRole('button', { name: 'Search administration' }).click();
  const selected = search.getByRole('option', { selected: true });
  const input = search.getByRole('combobox');
  await input.press('ArrowDown');
  const selectedPage = await selected.getAttribute('href');
  recent.resolve();
  await expect(search.getByText('Recent records')).toBeVisible();
  await expect(found).toBeVisible();
  await expect(selected).toHaveAttribute('href', selectedPage);

  const results = Promise.withResolvers();
  await page.route('**/navigation/records?q=DEMO', async route => {
    await results.promise;
    await route.continue();
  }, { times: 1 });
  await input.fill('DEMO');
  await input.press('ArrowDown');
  await expect(selected).toContainText('Demo sellers');
  results.resolve();
  await expect(found).toBeVisible();
  await expect(selected).toContainText('Demo sellers');
  await input.press('Enter');
  await expect(page).toHaveURL(/\/admin\/demo-sellers$/);
});

const dashboard = process.env.FLINT_BASE_PATH || '/admin';

test('keyboard focus follows a moved pin, including a folded Favorites group', async ({ page }) => {
  await signIn(page);
  await page.goto(dashboard);
  const nav = page.getByRole('navigation', { name: 'Administration' });
  const button = name => nav.getByRole('button', { name, exact: true });
  const favorites = nav.getByRole('button', { name: /^favorites$/i });
  const home = nav.getByRole('link', { name: 'Home', exact: true });
  await button('Pin Demo products').press('Enter');
  await expect(button('Unpin Demo products')).toBeFocused();
  await favorites.press('Space');
  await expect(favorites).toHaveAttribute('aria-expanded', 'false');
  await page.keyboard.press('Tab');
  await expect(home).toBeFocused();

  await button('Pin Demo sellers').focus();
  await page.keyboard.down('Enter');
  try {
    await expect(favorites).toBeFocused();
    await page.keyboard.down('Enter');
  } finally {
    await page.keyboard.up('Enter');
  }
  await expect(favorites).toHaveAttribute('aria-expanded', 'false');
  await page.keyboard.press('Enter');
  await expect(button('Unpin Demo sellers')).toBeVisible();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole('button', { name: 'Open navigation' }).press('Enter');
  await button('Unpin Demo sellers').press('Space');
  await expect(button('Pin Demo sellers')).toBeFocused();
  // The user can leave the button before the change is committed.
  const release = Promise.withResolvers();
  await page.route('**/settings/workspace', async route => {
    await release.promise;
    await route.continue();
  }, { times: 1 });
  try {
    await button('Unpin Demo products').press('Enter');
    await home.focus();
  } finally {
    release.resolve();
  }
  await expect(favorites).toHaveCount(0);
  await expect(home).toBeFocused();
});

async function openDashboard(page, value) {
  await signIn(page);
  await page.goto(dashboard);
  await writeLayout(page, value);
}

// Vary the host's dashboard declarations for a single Inertia visit. All reads
// and writes of the personal layout still use the starter's Workspace.
async function visitWidgetVariant(page, configure) {
  await page.goto(dashboard + '/categories');
  await page.route('**' + dashboard, async route => {
    const response = await route.fetch();
    const data = await response.json();
    configure(data.props);
    await fulfillModified(route, response, { json: data });
  }, { times: 1 });
  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Home', exact: true }).click();
  await expect(page.locator('.flint-widget-editor')).toBeVisible();
}

test('mobile search keeps the selected result visible after scrolling, filtering and reopening', async ({ page }) => {
  await signIn(page);
  const longTitle = 'Shipment' + 'Q'.repeat(96);
  await visitWidgetVariant(page, props => {
    props.searchItems = Array.from({ length: 14 }, (_, i) => ({
      title: i === 1 ? longTitle : 'Shipment ' + i,
      url: dashboard + '/categories?page=' + (i + 1),
    }));
  });
  await page.route('**/navigation/records*', route => route.fulfill({ json: { items: [] } }));
  await page.setViewportSize({ width: 320, height: 568 });
  const open = page.getByRole('button', { name: 'Search administration' });
  const dialog = page.getByRole('dialog', { name: 'Search administration' });
  const input = dialog.getByRole('combobox');
  const results = dialog.getByRole('listbox');
  const selected = results.getByRole('option', { selected: true });
  const scrollToEnd = () => results.evaluate(list => { list.scrollTop = list.scrollHeight });
  await open.press('Enter');
  await expect(input).toBeFocused();
  await expect(results).toContainText(longTitle);
  expect(await results.evaluate(list => list.scrollWidth <= list.clientWidth)).toBe(true);
  await scrollToEnd();
  await expect(selected).not.toBeInViewport();
  await input.fill('Shipment');
  await expect(selected).toBeInViewport({ ratio: 1 });
  await scrollToEnd();
  await input.press('Escape');
  await expect(open).toBeFocused();
  await open.press('Enter');
  await expect(input).toHaveValue('');
  await expect(selected).toBeInViewport({ ratio: 1 });

  await page.setViewportSize({ width: 844, height: 390 });
  const shortcuts = dialog.locator('.flint-search-help summary');
  expect((await shortcuts.boundingBox()).height).toBeGreaterThanOrEqual(44);
  await shortcuts.click();
  await expect(dialog.locator('.flint-search-help kbd').last()).toBeInViewport({ ratio: 1 });
  await input.press('ArrowUp');
  await expect(selected).toContainText('Shipment 13');
  await expect(selected).toBeInViewport({ ratio: 1 });
  await expect(input).toBeInViewport({ ratio: 1 });
});

async function writeLayout(page, value, key = 'dashboard') {
  const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  const revision = props.workspace.entries?.[key]?.revision ?? '0';
  const saved = await page.request.post(props.workspace.url, {
    headers: { 'X-CSRF-Token': await page.locator('meta[name="csrf-token"]').getAttribute('content') },
    data: { key, revision, value },
  });
  expect(saved.status()).toBe(200);
  await page.reload();
}

function widgetEditor(page) {
  const editor = page.locator('.flint-widget-editor');
  const button = name => editor.getByRole('button', { name, exact: true });
  return {
    editor, button,
    toggle: () => editor.locator('summary').click(),
    width: (title = 'Total products') => editor.getByRole('combobox', { name: 'Width · ' + title, exact: true }),
    card: page.getByRole('region', { name: 'Total products' }),
    async save() {
      const [response] = await Promise.all([workspaceSaved(page, 'dashboard'), button('Save').click()]);
      await expect(editor).toHaveJSProperty('open', false);
      return (await response.json()).value;
    },
  };
}

test('a metric destination leaves the links inside the card clickable', async ({ page }) => {
  await signIn(page);
  await visitWidgetVariant(page, props => {
    props.dashboardWidgets = [{
      kind: 'metric', key: 'visits', title: 'Visits', span: 6, value: '3', metricUrl: dashboard,
      items: [{ label: 'Browse categories', url: dashboard + '/categories', value: 2 }],
    }];
  });
  const metric = page.getByRole('region', { name: 'Visits' });
  await expect(metric.getByRole('link', { name: 'Visits' })).toHaveAttribute('href', dashboard);
  await metric.getByRole('link', { name: 'Browse categories' }).click();
  await expect(page).toHaveURL(dashboard + '/categories');
});

test('widget empty states follow the language and stay distinct from errors and zero', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  await visitWidgetVariant(page, props => {
    // Keep this independent of changes made to the starter's categories by other tests.
    props.dashboardWidgets = [
      { kind: 'activity', key: 'activity', title: 'Feed', span: 6, emptyState: {
        text: 'No category changes yet', translations: { ru: 'Изменений категорий пока нет' },
      } },
      { kind: 'list', key: 'literal', title: 'Jobs', span: 6, emptyState: { text: '<b>No jobs</b>' } },
      { kind: 'chart', key: 'legacy', title: 'History', span: 3 },
      { kind: 'monitor', key: 'failed', title: 'Health', span: 3, failed: true },
      { kind: 'metric', key: 'zero', title: 'Visits', span: 3, value: '0' },
    ];
  });
  const card = name => page.getByRole('region', { name, exact: true });
  await expect(card('Feed')).toContainText('No category changes yet');
  await expect(card('History')).toContainText('No data yet.');
  await expect(card('Health').getByRole('status')).toHaveText('Unable to load widget.');
  await expect(card('Visits').locator('strong')).toHaveText('0');
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  try {
    await expect(card('Feed')).toContainText('Изменений категорий пока нет');
    await expect(card('Jobs')).toContainText('<b>No jobs</b>');
    await expect(card('History')).toContainText('Пока нет данных.');
    await expect(card('Health').getByRole('status')).toHaveText('Не удалось загрузить виджет.');
    await expect(page.locator('.flint-widget').getByText('Пока нет данных.', { exact: true })).toHaveCount(1);
  } finally {
    await page.locator('.flint-locale summary').click();
    await page.getByRole('button', { name: 'English', exact: true }).click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
    await expect(page.locator('.flint-locale')).toHaveAttribute('aria-busy', 'false');
  }
  await expect(card('Feed')).toContainText('No category changes yet');
});

test('the keyboard follows a moved widget and Escape discards the preview without saving', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { editor, button, width } = widgetEditor(page);
  const summary = editor.locator('summary');
  const activity = editor.getByRole('checkbox', { name: 'Recent category changes' });
  const writes = [];
  page.on('request', request => {
    if (request.method() === 'POST' && request.url().endsWith(dashboard + '/settings/workspace')) writes.push(request);
  });
  await summary.press('Enter');
  await page.keyboard.press('Tab');
  await expect(activity).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(width('Recent category changes')).toBeFocused();
  await page.keyboard.press('Shift+Tab');
  await page.keyboard.press('Space');
  await expect(activity).not.toBeChecked();
  const up = button('Move up · Total products');
  const down = button('Move down · Total products');
  await down.press('Enter');
  await expect(down).toBeFocused();
  await expect(editor.getByRole('status')).toContainText('Total products, position 3 of 4');
  await page.keyboard.press('Space');
  await expect(up).toBeFocused();
  await expect(down).toBeDisabled();
  for (let i = 0; i < 3; i++) await page.keyboard.press('Enter');
  await expect(up).toBeDisabled();
  await expect(down).toBeFocused();
  await expect(editor.getByRole('checkbox').first()).toHaveAccessibleName('Total products');
  await page.keyboard.press('Escape');
  await expect(editor).toHaveJSProperty('open', false);
  await expect(summary).toBeFocused();
  await expect(page.locator('.flint-widget h2').first()).toHaveText('Recent category changes');
  await summary.press('Space');
  await width().selectOption('6');
  await width().press('Escape');
  await expect(summary).toBeFocused();
  await expect(editor).toHaveJSProperty('open', false);
  await expect(page.getByRole('region', { name: 'Total products' })).toHaveCSS('grid-column-start', 'span 3');
  // When the native picker is open, Escape belongs to the browser.
  await summary.press('Space');
  await width().selectOption('6');
  await width().press('Alt+ArrowDown');
  await expect(editor.locator('select:open')).toHaveCount(1);
  await page.keyboard.press('Escape');
  await expect(editor).toHaveJSProperty('open', true);
  await expect(width()).toHaveValue('6');
  expect(writes).toHaveLength(0);
});

test('holding Enter cannot reverse a widget move or reopen a dismissed editor', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { editor, button, toggle } = widgetEditor(page);
  const holdEnter = async control => {
    await control.focus();
    await page.keyboard.down('Enter');
    await page.keyboard.down('Enter');
    await page.keyboard.up('Enter');
  };
  await toggle();
  await holdEnter(button('Move up · Total products'));
  await expect(editor.getByRole('checkbox').first()).toHaveAccessibleName('Total products');
  await expect(button('Move down · Total products')).toBeFocused();
  await holdEnter(button('Cancel'));
  await expect(editor).toHaveJSProperty('open', false);
});

test('rapid widget moves and an immediate save use the latest draft', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { editor, button, toggle } = widgetEditor(page);
  const actAndSave = async control => {
    const saved = workspaceSaved(page, 'dashboard');
    await control.evaluate(element => {
      const save = element.closest('details').querySelector('.flint-widget-controls button:last-child');
      element.click();
      save.click();
    });
    await expect(editor).toHaveJSProperty('open', false);
    return (await (await saved).json()).value;
  };
  await toggle();
  // The second click lands on the same button before it becomes disabled.
  await button('Move up · Total products').evaluate(b => { b.click(); b.click(); });
  await expect(editor.getByRole('checkbox').first()).toHaveAccessibleName('Total products');
  await expect(editor.getByRole('status')).toHaveText('Total products, position 1 of 4.');
  expect((await actAndSave(button('Move down · Recent category changes'))).order)
    .toEqual(['product-count', 'category-state', 'category-activity', 'quick-actions']);
  await toggle();
  expect((await actAndSave(button('Reset widgets'))).order)
    .toEqual(['category-activity', 'product-count', 'category-state', 'quick-actions']);
});

test('widget feedback follows the active language while the editor remains open', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { editor, button, toggle } = widgetEditor(page);
  await toggle();
  await button('Move up · Total products').click();
  await page.route('**/settings/workspace', route => route.abort(), { times: 1 });
  await button('Save').click();
  await expect(editor.getByRole('alert')).toHaveText('Could not save settings.');
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  try {
    await expect(editor.getByRole('checkbox').first()).toHaveAccessibleName('Всего товаров');
    await expect(editor.getByRole('status')).toHaveText('Всего товаров, позиция 1 из 4.');
    await expect(editor.getByRole('alert')).toHaveText('Не удалось сохранить настройки.');
  } finally {
    await page.locator('.flint-locale summary').click();
    await page.getByRole('button', { name: 'English', exact: true }).click();
  }
  await expect(editor.getByRole('alert')).toHaveText('Could not save settings.');
  await button('Cancel').click();
});

test('a failed widget request focuses the error and keeps the draft for retry', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { editor, button, toggle, width, save } = widgetEditor(page);
  await toggle();
  await width().selectOption('6');
  await page.route('**/settings/workspace', route => route.abort(), { times: 1 });
  await button('Save').press('Enter');
  await expect(editor.getByRole('alert')).toHaveText('Could not save settings.');
  await expect(editor.getByRole('alert')).toBeFocused();
  await expect(width()).toHaveValue('6');
  expect((await save()).spans).toEqual({ 'product-count': 6 });
  await expect(editor.locator('summary')).toBeFocused();
  await toggle();
  await button('Reset widgets').click();
  await save();
});

test('changes widget layout across reloads and restores defaults', async ({ page }) => {
  // A layout saved under the original widget keys must survive the new Go declarations.
  await openDashboard(page, {
    order: ['quick-actions', 'product-count', 'category-activity', 'category-state'],
    hidden: ['category-state'],
  });
  const headings = page.locator('.flint-widget h2');
  await expect(headings).toHaveText(['Quick actions', 'Total products', 'Recent category changes']);
  const actions = page.getByRole('region', { name: 'Quick actions' });
  await expect(actions.getByRole('link')).toHaveText(['Add category']);
  await expect(actions.getByRole('link')).toHaveAttribute('href', dashboard + '/categories/create');
  const { card, editor, button, toggle, width, save } = widgetEditor(page);
  await expect(card.locator('strong')).toHaveText('3');
  await toggle();
  await width().selectOption('6');
  await editor.getByRole('button', { name: /Move up.*Total products/ }).click();
  const visible = editor.getByRole('checkbox', { name: 'Total products' });
  await visible.uncheck();
  await save();
  await page.reload();
  await expect(card).toHaveCount(0);
  await toggle();
  await expect(editor.getByRole('checkbox').first()).toHaveAccessibleName('Total products');
  await visible.check();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  await button('Reset widgets').click();
  await expect(width()).toHaveValue('');
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
  await save();
  await page.reload();
  await expect(headings).toHaveText(['Recent category changes', 'Total products', 'Category status', 'Quick actions']);
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
});

test('previews, cancels and saves explicit widget widths without redundant writes', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { card, editor, button, toggle, width, save } = widgetEditor(page);
  const writes = [];
  page.on('request', request => {
    if (request.method() === 'POST' && request.url().endsWith(dashboard + '/settings/workspace') &&
        request.postDataJSON().key === 'dashboard') writes.push(request);
  });
  await toggle();
  await expect(width().locator('option')).toHaveCount(13);
  await width().press('6');
  await expect(width()).toHaveValue('6');
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  await button('Cancel').click();
  await expect(editor.locator('summary')).toBeFocused();
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
  await toggle();
  // Browsers coalesce toggle events when the editor reopens in the same task.
  for (const dismiss of [button('Cancel'), editor.locator('summary')]) {
    await width().selectOption('6');
    await expect(card).toHaveCSS('grid-column-start', 'span 6');
    await dismiss.evaluate(control => {
      const summary = control.closest('details').querySelector('summary');
      control.click();
      summary.click();
    });
    await expect(width()).toHaveValue('');
    await expect(card).toHaveCSS('grid-column-start', 'span 3');
  }
  await button('Save').click();
  await expect(editor).toHaveJSProperty('open', false);
  expect(writes).toHaveLength(0);

  await toggle();
  await width().selectOption('3');
  expect((await save()).spans).toEqual({ 'product-count': 3 });
  await toggle();
  await expect(width()).toHaveValue('3');
  await width().selectOption('6');
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  const pending = Promise.withResolvers();
  await page.route('**/settings/workspace', async route => {
    await pending.promise;
    await route.continue();
  }, { times: 1 });
  const saved = workspaceSaved(page, 'dashboard');
  // Neither another Save nor Cancel can interrupt the write before the next render.
  const action = page.getByRole('region', { name: 'Quick actions' }).getByRole('link').first();
  await button('Save').evaluate(control => {
    const cancel = [...control.closest('details').querySelectorAll('button')].find(b => b.textContent === 'Cancel');
    control.click();
    control.click();
    cancel.click();
  });
  try {
    await expect(editor).toHaveJSProperty('open', true);
    await expect(button('Save')).toBeDisabled();
    await expect(button('Cancel')).toBeDisabled();
    await expect(width()).toBeDisabled();
    await editor.locator('summary').press('Escape');
    await expect(editor).toHaveJSProperty('open', true);
    await action.focus();
  } finally {
    pending.resolve();
  }
  await saved;
  await expect(editor).toHaveJSProperty('open', false);
  await expect(action).toBeFocused();
  await toggle();
  await button('Reset widgets').click();
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
  await toggle();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  expect(writes).toHaveLength(2);
  await page.reload();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  // A client without a width picker only submits order and visibility.
  await writeLayout(page, { order: ['product-count'], hidden: ['category-state'] });
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  await toggle();
  await expect(width()).toHaveValue('6');
  await width().selectOption('');
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
  expect((await save()).spans).toEqual({});
  await toggle();
  await button('Reset widgets').click();
  await save();
});

test('Back restores the confirmed widget layout and its revision for the next save', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { card, toggle, width, save, button } = widgetEditor(page);
  await toggle();
  await width().selectOption('6');
  await save();
  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Categories', exact: true }).click();
  await expect(page).toHaveURL(dashboard + '/categories');
  await page.goBack();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  await toggle();
  await width().selectOption('12');
  await button('Cancel').click();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  await toggle();
  await button('Reset widgets').click();
  expect((await save()).spans).toEqual({});
  await page.reload();
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
});

test('resetting visible widgets preserves widths under temporarily unavailable keys', async ({ page }) => {
  const unavailable = { hasOwnProperty: 5, __v_isReactive: 7, constructor: 8, ['__proto__']: 2 };
  await openDashboard(page, {
    order: ['product-count', 'hasOwnProperty', 'category-activity'],
    hidden: ['constructor'], spans: { ...unavailable, 'product-count': 6 },
  });
  const { toggle, save, button } = widgetEditor(page);
  await toggle();
  await button('Reset widgets').click();
  const layout = await save();
  expect(layout.spans).toEqual(unavailable);
  expect(layout.order[1]).toBe('hasOwnProperty');
  expect(layout.hidden).toEqual(['constructor']);
  await page.reload();
  await writeLayout(page, { order: [], hidden: [], spans: {} });
});

test('a late widget save cannot lend its revision to an older draft after Back', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { card, toggle, width, button, editor } = widgetEditor(page);
  const committed = Promise.withResolvers();
  const release = Promise.withResolvers();
  await page.route('**/settings/workspace', async route => {
    const response = await route.fetch();
    committed.resolve(response.status());
    await release.promise;
    await route.fulfill({ response });
  }, { times: 1 });
  await toggle();
  await width().selectOption('6');
  const saved = workspaceSaved(page, 'dashboard');
  try {
    await button('Save').click();
    expect(await committed.promise).toBe(200);
    await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Categories', exact: true }).click();
    await expect(page).toHaveURL(dashboard + '/categories');
    await page.goBack();
    await expect(card).toHaveCSS('grid-column-start', 'span 3');
    await toggle();
    await width('Quick actions').selectOption('12');
  } finally {
    release.resolve();
  }
  await saved;
  await button('Save').click();
  await expect(editor.getByRole('alert')).toContainText('These settings changed elsewhere.');
  await page.reload();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
});

test('a returning widget keeps its pinned width until reset, then follows the host default', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: { 'product-count': 3, 'quick-actions': 9 } });
  const { card, toggle, save, button } = widgetEditor(page);
  await visitWidgetVariant(page, props => {
    props.dashboardWidgets = props.dashboardWidgets.filter(widget => widget.key !== 'product-count');
  });
  await expect(card).toHaveCount(0);
  await toggle();
  await button('Reset widgets').click();
  expect((await save()).spans).toEqual({ 'product-count': 3 });
  await visitWidgetVariant(page, props => {
    props.dashboardWidgets.find(widget => widget.key === 'product-count').span = 6;
  });
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
  await toggle();
  await button('Reset widgets').click();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
  expect((await save()).spans).toEqual({});
  await page.reload();
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
});

test('without the widget width flag the original editor keeps drafts and omits spans', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: { 'product-count': 6 } });
  await visitWidgetVariant(page, props => {
    delete props.workspace.dashboardWidths;
    delete props.workspace.entries.dashboard.value.spans;
  });
  const { card, editor, toggle, button } = widgetEditor(page);
  await expect(card).toHaveCSS('grid-column-start', 'span 3');
  await toggle();
  await expect(editor.getByRole('combobox')).toHaveCount(0);
  await expect(button('Cancel')).toHaveCount(0);
  await editor.getByRole('checkbox', { name: 'Category status' }).uncheck();
  await toggle();
  await expect(page.getByRole('region', { name: 'Category status' })).toHaveCount(0);
  await toggle();
  await editor.locator('summary').press('Escape');
  await expect(editor).toHaveJSProperty('open', false);
  await toggle();
  await expect(editor.getByRole('checkbox', { name: 'Category status' })).not.toBeChecked();
  const [saved] = await Promise.all([workspaceSaved(page, 'dashboard'), button('Save').click()]);
  expect(saved.request().postDataJSON().value).not.toHaveProperty('spans');
  await page.reload();
  await expect(card).toHaveCSS('grid-column-start', 'span 6');
});

test('the widget editor reports a full layout without deleting unavailable widths', async ({ page }) => {
  const spans = Object.fromEntries(Array.from({ length: 100 }, (_, index) => ['missing-' + index, 3]));
  await openDashboard(page, { order: [], hidden: [], spans });
  const { editor, width, toggle, button } = widgetEditor(page);
  await toggle();
  await width().selectOption('6');
  const rejected = page.waitForResponse(r => r.url().endsWith('/settings/workspace') && r.status() === 422);
  await button('Save').click();
  await rejected;
  await expect(editor.getByRole('alert')).toContainText('These settings exceed the size limit.');
  await expect(editor.getByRole('alert')).toBeFocused();
  await expect(width()).toHaveValue('6');
  await page.reload();
  const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  expect(props.workspace.entries.dashboard.value.spans).toEqual(spans);
  await writeLayout(page, { order: [], hidden: [], spans: {} });
});

test('a conflicting widget save keeps the second tab’s draft open until reload', async ({ page, context }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const other = await context.newPage();
  await other.goto(dashboard);
  const first = widgetEditor(page);
  const second = widgetEditor(other);
  await second.toggle();
  await second.width().selectOption('12');
  await first.toggle();
  await first.width().selectOption('6');
  await first.save();
  const conflict = other.waitForResponse(r => r.url().endsWith('/settings/workspace') && r.status() === 409);
  await second.button('Save').click();
  await conflict;
  await expect(second.editor.getByRole('alert')).toContainText('These settings changed elsewhere.');
  await expect(second.editor.getByRole('alert')).toBeFocused();
  await expect(second.width()).toHaveValue('12');
  await expect(second.card).toHaveCSS('grid-column-start', 'span 12');
  await other.reload();
  await expect(second.card).toHaveCSS('grid-column-start', 'span 6');
  await first.toggle();
  await first.button('Reset widgets').click();
  await first.save();
});

test('phone widget editor keeps desktop widths available on demand without changing their values', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  const { editor, width, toggle, save } = widgetEditor(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await toggle();
  const widths = editor.getByRole('button', { name: 'Desktop widths' });
  await expect(widths).toHaveAttribute('aria-expanded', 'false');
  await expect(editor.getByRole('combobox')).toHaveCount(0);
  await expect(editor.getByRole('checkbox').first()).toBeVisible();
  await widths.click();
  await width().selectOption('6');
  await widths.click();
  await expect(editor.getByRole('combobox')).toHaveCount(0);
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(widths).toBeHidden();
  await expect(width()).toHaveValue('6');
  expect((await save()).spans['product-count']).toBe(6);
});

test('narrow widget contents and the editor fit desktop, tablet and mobile layouts', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  await visitWidgetVariant(page, props => {
    props.dashboardWidgets.push({
      kind: 'activity', key: 'long', title: 'Recent changes to the online store categories', span: 3,
      emptyState: { text: 'AnExtremelyLongLabelWithoutSpacesToTestHowTheWidgetWrapsText'.repeat(2) },
    });
    for (const kind of ['list', 'monitor', 'chart']) {
      props.dashboardWidgets.push({
        kind, key: kind, title: kind, span: 3,
        items: [{ label: 'LongUnbrokenLabel', detail: 'LongUnbrokenDetail', value: 24 }],
      });
    }
  });
  const { card, width, toggle } = widgetEditor(page);
  await toggle();
  for (const title of ['Quick actions', 'Category status', 'Recent category changes', 'list', 'monitor', 'chart']) {
    await width(title).selectOption('1');
    await expect(page.getByRole('region', { name: title })).toHaveCSS('grid-column-start', 'span 1');
  }
  await width().selectOption('12');
  for (const [pixels, start] of [
    [1280, 'span 12'], [961, 'span 12'], [960, 'span 6'], [800, 'span 6'], [673, 'span 6'],
    [672, '1'], [390, '1'], [320, '1'],
  ]) {
    await page.setViewportSize({ width: pixels, height: 820 });
    await expect(card).toHaveCSS('grid-column-start', start);
    if (start === '1') await expect(card).toHaveCSS('grid-column-end', '-1');
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth &&
      [...document.querySelectorAll('.flint-widget, .flint-widget-editor')].every(el => el.scrollWidth <= el.clientWidth + 1)
    )).toBe(true);
  }
});

test('a default sort keeps a record opened from global search in view', async ({ page }) => {
  await signIn(page);
  const list = '/admin/demo-products';
  const views = page.getByRole('combobox', { name: 'Saved views' });
  const button = name => page.getByRole('button', { name, exact: true });
  const chooseDefault = async id => {
    await Promise.all([workspaceSaved(page, 'grid:demo-products'), views.selectOption(id)]);
    if (id) await expect(page).toHaveURL(/sort=name/);
    else await expect(page).not.toHaveURL(/sort=name/);
    await button('Customize view').click();
    await Promise.all([workspaceSaved(page, 'grid:demo-products'), button('Make default').click()]);
    await button('Done').click();
  };
  await page.goto(list);
  await chooseDefault('by-name');
  await page.goto('/admin');
  await page.getByRole('button', { name: 'Search administration' }).click();
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox').fill('DEMO-LAMP');
  await search.getByRole('option', { name: /Signal Lamp/ }).click();
  const detail = page.locator('.flint-record-detail[open]');
  await expect(detail).toContainText('Signal Lamp');
  await page.reload();
  await expect(detail).toContainText('Signal Lamp');
  await expect(page).toHaveURL(/navigation\/records\/demo-products\//);
  await page.goto(list);
  await expect(page).toHaveURL(/sort=name/);
  await chooseDefault('');
});

test('shortcuts and an external badge refresh leave the form draft intact', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/categories');
  await page.getByRole('button', { name: 'Search administration' }).focus();
  await page.keyboard.press('?');
  await expect(page.locator('.flint-search-help[open]')).toBeVisible();
  await page.keyboard.press('Escape');
  await page.keyboard.press('Alt+n');
  await expect(page).toHaveURL(/\/categories\/create/);
  const name = page.getByRole('textbox', { name: 'Name', exact: true });
  await name.fill('Draft for badge refresh');
  const refreshed = page.waitForResponse(response => response.request().headers()['x-inertia-partial-data'] === 'navigationBadges');
  await page.evaluate(() => window.dispatchEvent(new Event('flint:refresh-badges')));
  expect((await refreshed).ok()).toBe(true);
  await expect(name).toHaveValue('Draft for badge refresh');
  const save = page.locator('[data-flint-save]');
  await save.evaluate(button => button.addEventListener('click', event => {
    event.preventDefault();
    button.dataset.clicked = 'true';
  }));
  await page.getByRole('link', { name: 'Back to application' }).click();
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await expect(discard).toBeVisible();
  await page.keyboard.press('Control+s');
  await expect(save).not.toHaveAttribute('data-clicked', 'true');
  await discard.getByRole('button', { name: 'Cancel' }).click();
  await name.press('Control+s');
  await expect(save).toHaveAttribute('data-clicked', 'true');
});
