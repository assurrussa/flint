import { expect, test } from '@playwright/test';
import { signIn } from './support.js';

async function workspaceSaved(page, key) {
  const saved = await page.waitForResponse(response => response.url().endsWith('/settings/workspace') &&
    response.request().method() === 'POST' && response.request().postDataJSON().key === key);
  expect(saved.status()).toBe(200);
  return saved;
}

test('pins permitted menu links and opens authorized search results and recent records', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin');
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

async function openDashboard(page, value) {
  await signIn(page);
  await page.goto(dashboard);
  await writeLayout(page, value);
}

// Vary the host's widget declarations for a single Inertia visit. All reads
// and writes of the personal layout still use the starter's Workspace.
async function visitWidgetVariant(page, configure) {
  await page.goto(dashboard + '/categories');
  await page.route('**' + dashboard, async route => {
    const response = await route.fetch();
    const data = await response.json();
    configure(data.props);
    await route.fulfill({ response, json: data });
  }, { times: 1 });
  await page.getByRole('navigation', { name: 'Administration' }).getByRole('link', { name: 'Home', exact: true }).click();
  await expect(page.locator('.flint-widget-editor')).toBeVisible();
}

async function writeLayout(page, value) {
  const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  const revision = props.workspace.entries?.dashboard?.revision ?? '0';
  const saved = await page.request.post(props.workspace.url, {
    headers: { 'X-CSRF-Token': await page.locator('meta[name="csrf-token"]').getAttribute('content') },
    data: { key: 'dashboard', revision, value },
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
  } finally {
    pending.resolve();
  }
  await saved;
  await expect(editor).toHaveJSProperty('open', false);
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
  await expect(second.width()).toHaveValue('12');
  await expect(second.card).toHaveCSS('grid-column-start', 'span 12');
  await other.reload();
  await expect(second.card).toHaveCSS('grid-column-start', 'span 6');
  await first.toggle();
  await first.button('Reset widgets').click();
  await first.save();
});

test('narrow widget contents and the editor fit desktop, tablet and mobile layouts', async ({ page }) => {
  await openDashboard(page, { order: [], hidden: [], spans: {} });
  await visitWidgetVariant(page, props => {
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
  for (const [pixels, start] of [[1280, 'span 12'], [800, 'span 6'], [390, '1']]) {
    await page.setViewportSize({ width: pixels, height: 820 });
    await expect(card).toHaveCSS('grid-column-start', start);
    if (pixels === 390) await expect(card).toHaveCSS('grid-column-end', '-1');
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
  await button('Search administration').click();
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
