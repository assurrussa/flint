import { copyFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const refresh = process.env.FLINT_TEST_ORDER_SCREENSHOTS === '1';
const orders = '/panel/demo-orders';
const sellers = '/panel/demo-sellers';
const products = '/panel/demo-products';
const sellerName = 'Northwind Works';

function button(scope, name) {
  return scope.getByRole('button', { name, exact: true });
}

function line(scope, index = 0) {
  return scope.locator('tr.flint-repeat-row').nth(index);
}

function product(scope, index) {
  return line(scope, index).getByRole('combobox', { name: 'Product' });
}

function quantity(scope, index) {
  return line(scope, index).getByLabel('Quantity');
}

async function choose(field, name) {
  await field.fill(name);
  await field.page().getByRole('option', { name, exact: true }).click();
  await expect(field).toHaveValue(name);
}

async function total(scope, amount) {
  await expect(scope.getByLabel('Total', { exact: true })).toHaveText('RUB ' + amount);
}

async function capture(page, info, name) {
  const path = info.outputPath(name + '.png');
  await page.mouse.move(1, 1);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path, animations: 'disabled' });
  const image = {
    'desktop-react': 'starter-order-react', 'mobile-vue': 'starter-order-mobile-vue',
    'status-react': 'order-status-react', 'status-mobile-vue': 'order-status-mobile-vue',
  }[name + '-' + info.project.name];
  if (image && refresh) {
    await copyFile(path, new URL('../../../../docs/' + image + '.png', import.meta.url));
  }
  await info.attach(name, { path, contentType: 'image/png' });
}

test('dashboard opens the authorized order list and filters by status', async ({ page }) => {
  await signInDirectory(page);
  await page.goto('/panel');
  const metric = page.getByRole('link', { name: 'Total orders', exact: true });
  const distribution = page.getByRole('region', { name: 'Orders by status' });
  await expect(page.getByRole('region', { name: 'Recent orders' })).toContainText('RUB');
  const shortcut = page.getByRole('link', { name: 'New order', exact: true });
  await expect(shortcut).toHaveAttribute('href', orders + '/create');
  for (const width of [320, 390]) {
    await page.setViewportSize({ width, height: 640 });
    await expect(shortcut).toBeInViewport({ ratio: 1 });
    expect((await shortcut.boundingBox()).y).toBeLessThan((await distribution.boundingBox()).y);
  }
  await page.setViewportSize({ width: 1280, height: 810 });
  await metric.click();
  await expect(page).toHaveURL(url => url.pathname === orders && !url.search);
  await page.goBack();
  await distribution.getByRole('link', { name: 'Draft', exact: true }).click();
  await expect(page).toHaveURL(url => url.pathname === orders && url.searchParams.get('filter.status') === 'draft');
  await expect(page.locator('.flint-list .datagrid-table tbody tr').first()).toContainText('Draft');
});

test('order status links change the query without carrying the selection to a new list', async ({ page }, info) => {
  await signInDirectory(page);
  const query = { 'filter.search': 'pickup', 'filter.seller.name': sellerName, 'filter.fulfillment': 'pickup', sort: '-id' };
  await page.goto(orders + '?' + new URLSearchParams(query));
  const bar = page.getByRole('navigation', { name: 'Status', exact: true });
  const link = name => bar.getByRole('link', { name, exact: true });
  await expect(bar.getByRole('link')).toHaveText(['All', 'Draft', 'Confirmed', 'Processing', 'Completed', 'Cancelled']);
  await expect(link('All')).toHaveAttribute('aria-current', 'page');
  const first = page.getByRole('checkbox', { name: 'Select record 1', exact: true });
  const selection = page.getByRole('group', { name: 'Selected records' });
  await first.check();
  await expect(selection).toBeVisible();
  await link('Draft').focus();
  await page.keyboard.press('Enter');
  await expect(link('Draft')).toHaveAttribute('aria-current', 'page');
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual({ ...query, 'filter.status': 'draft' });
  await expect(first).not.toBeChecked();
  await expect(selection).toHaveCount(0);
  await link('Processing').click();
  await expect(link('Processing')).toHaveAttribute('aria-current', 'page');
  await expect(page.locator('.flint-list .datagrid-empty')).toBeVisible();
  await page.reload();
  await expect(link('Processing')).toHaveAttribute('aria-current', 'page');
  await page.goBack();
  await expect(link('Draft')).toHaveAttribute('aria-current', 'page');
  await link('All').click();
  await expect(link('All')).toHaveAttribute('aria-current', 'page');
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual(query);

  await page.goto(orders + '?filter.status=draft');
  await expect(link('Draft')).toHaveAttribute('aria-current', 'page');
  await expect(link('Processing')).toHaveAttribute('href', orders + '?filter.status=processing');
  const tab = page.context().waitForEvent('page');
  await link('Processing').click({ button: 'middle' });
  const other = await tab;
  await expect(other.getByRole('navigation', { name: 'Status' }).getByRole('link', { name: 'Processing' }))
    .toHaveAttribute('aria-current', 'page');
  await other.close();
  await expect(link('Draft')).toHaveAttribute('aria-current', 'page');
  await page.setViewportSize({ width: 1280, height: 810 });
  await capture(page, info, 'status');
  await page.setViewportSize({ width: 390, height: 844 });
  await capture(page, info, 'status-mobile');
  await page.setViewportSize({ width: 320, height: 640 });
  await page.locator('details.flint-utilities > summary').click();
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  try {
    const ru = page.getByRole('navigation', { name: 'Статус', exact: true });
    const cancelled = ru.getByRole('link', { name: 'Отменён' });
    await cancelled.click();
    await expect(cancelled).toHaveAttribute('aria-current', 'page');
    await expect(cancelled).toBeInViewport({ ratio: 1 });
    expect(await ru.evaluate(node => node.scrollWidth <= node.clientWidth && document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  } finally {
    if (!await page.locator('.flint-locale summary').isVisible()) await page.locator('details.flint-utilities > summary').click();
    await page.locator('.flint-locale summary').click();
    await button(page, 'English').click();
    await expect(page.locator('html')).toHaveAttribute('lang', 'en');
  }
});

test('list recovery preserves a custom search verbatim and retains an empty exact filter', async ({ page }) => {
  await signInDirectory(page);
  const empty = page.locator('.flint-list .datagrid-empty[role="status"]');
  const search = page.getByRole('searchbox', { name: 'Search' });
  await page.goto(orders + '?filter.search=%20pickup%20&filter.fulfillment=missing');
  await expect(empty).toHaveText('No records match this search and these filters.');
  await button(page, 'Reset filters').click();
  await expect(empty).toHaveText('No results for this search.');
  await expect(search).toHaveValue(' pickup ');
  expect(Object.fromEntries(new URL(page.url()).searchParams)).toEqual({ 'filter.search': ' pickup ' });
  await page.goto(orders + '?filter.search=%20%20%20');
  await expect(empty).toHaveText('No results for this search.');
  await expect(search).toHaveValue('   ');

  await page.goto(orders + '?filter.status=&page=999');
  await expect(empty).toHaveText('No records on this page.');
  await page.getByRole('link', { name: 'Back to results', exact: true }).click();
  await expect(empty).toHaveText('No records match these filters.');
  expect(new URL(page.url()).searchParams.get('filter.status')).toBe('');
  await expect(page.getByRole('navigation', { name: 'Status' }).locator('[aria-current]')).toHaveCount(0);
  await button(page, 'Filters 1').click();
  await page.getByRole('textbox', { name: 'Seller', exact: true }).fill('Northwind');
  await button(page, 'Apply filters').click();
  await expect(page).toHaveURL(url => url.searchParams.get('filter.seller.name') === 'Northwind');
  expect(new URL(page.url()).searchParams.get('filter.status')).toBe('');
  await expect(button(page, 'Remove filter Status · Empty string')).toContainText('Empty string');
  await button(page, 'Reset filters').click();
  await expect(page).toHaveURL(new RegExp(orders + '$'));
  await expect(page.locator('.flint-list .datagrid-table tbody tr').first()).toBeVisible();
});

test('previews an order, keeps invalid selections, and saves the reordered items together', async ({ page }, info) => {
  test.setTimeout(60_000);
  await page.setViewportSize({ width: 1280, height: 810 });
  await signInDirectory(page);
  await page.goto(sellers + '/create');
  await page.getByLabel('Seller', { exact: true }).fill('Other studio');
  await button(page, 'Save').click();
  await expect(page).toHaveURL(new RegExp(sellers + '$'));

  await page.goto(orders + '/create');
  const seller = page.getByRole('combobox', { name: 'Seller' });
  await expect(page.locator('[data-section-key]')).toHaveCount(0);
  await button(page, 'Add item').click();
  await expect(product(page)).toBeDisabled();
  await expect(quantity(page)).toHaveValue('1');
  await choose(seller, sellerName);
  await choose(product(page), 'Desk Mat');
  await quantity(page).fill('2');
  await total(page, '3,000.00');
  await choose(seller, 'Other studio');
  await expect(product(page)).toHaveAttribute('aria-invalid', 'true');
  await expect(product(page)).toHaveValue('Desk Mat');
  await expect(quantity(page)).toHaveValue('2');
  await choose(seller, sellerName);
  await total(page, '3,000.00');
  await expect(product(page)).not.toHaveAttribute('aria-invalid', 'true');
  await button(page, 'Add item').click();
  await choose(product(page, 1), 'Cable Clip');
  await quantity(page, 1).fill('4');
  await total(page, '3,800.00');
  await button(line(page, 1), 'Move up').click();
  await expect(product(page)).toHaveValue('Cable Clip');
  await expect(quantity(page)).toHaveValue('4');
  await total(page, '3,800.00');

  const address = page.getByLabel('Address', { exact: true });
  await expect(address).toBeHidden();
  await page.getByLabel('Fulfillment').selectOption('delivery');
  await expect(address).toBeVisible();
  await address.fill('42 Market Street');
  await address.blur();
  await expect(line(page)).toHaveCSS('display', 'table-row');
  if (refresh) await page.setViewportSize({ width: 1280, height: 920 });
  await capture(page, info, 'desktop');
  await page.setViewportSize({ width: 390, height: 820 });
  await expect(line(page)).not.toHaveCSS('display', 'table-row');
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.locator('.flint-repeater').evaluate(section => {
    section.scrollIntoView({ block: 'start' });
    window.scrollBy(0, -65);
  });
  if (refresh) {
    await page.setViewportSize({ width: 390, height: 896 });
    await seller.evaluate(input => window.scrollBy({ top: input.getBoundingClientRect().top - 94, behavior: 'instant' }));
  }
  await capture(page, info, 'mobile');
  if (refresh) await page.setViewportSize({ width: 390, height: 820 });
  await quantity(page).fill('5');
  await total(page, '4,000.00');
  await button(page, 'Save').click();
  await expect(page).toHaveURL(new RegExp(orders + '$'));
  await page.setViewportSize({ width: 1280, height: 800 });
  const saved = page.getByRole('row').filter({ hasText: '4,000.00' });
  let detailRequests = 0;
  const detailPattern = /\/detail-values\?v=/;
  await page.route(detailPattern, route => {
    detailRequests++;
    if (detailRequests === 1) return route.fulfill({ status: 503 });
    if (detailRequests === 3) return route.fulfill({ status: 409 });
    return route.continue();
  });
  await page.reload();
  await expect(saved).toBeVisible();
  expect(detailRequests).toBe(0);
  await button(saved, 'View').click();
  const details = page.locator('.flint-record-detail[open]');
  await expect(details).toContainText('Could not load the record.');
  await expect(details).not.toContainText('42 Market Street');
  await capture(page, info, 'detail-retry');
  await button(details, 'Retry').click();
  await expect(details).toContainText('42 Market Street');
  expect(detailRequests).toBe(2);
  await expect(line(details)).toContainText('Cable Clip');
  await expect(line(details, 1)).toContainText('Desk Mat');
  await expect(button(details, 'Add item')).toHaveCount(0);
  await capture(page, info, 'detail-ready');
  // Reopen before the native close event from the previous dialog runs.
  await button(saved, 'View').evaluate(trigger => {
    document.querySelector('.flint-record-detail[open]').close();
    trigger.click();
  });
  await expect(button(details, 'Refresh list')).toBeVisible();
  await expect(details).not.toContainText('42 Market Street');
  await page.keyboard.press('Escape');
  await saved.getByRole('link', { name: 'Edit', exact: true }).click();
  const editor = page.locator('dialog.flint-editor-dialog[data-surface="drawer"]');
  await expect(product(editor)).toHaveValue('Cable Clip');
  await expect(quantity(editor)).toHaveValue('5');
  await expect(editor.getByLabel('Address', { exact: true })).toHaveValue('42 Market Street');
  const width = await editor.evaluate(element => element.offsetWidth);
  const addressField = editor.getByLabel('Address', { exact: true });
  await addressField.fill('Draft address');
  await button(editor, 'Expand editor').click();
  await expect.poll(() => editor.evaluate(element => element.offsetWidth)).toBeGreaterThan(width);
  await expect(addressField).toHaveValue('Draft address');
  await button(editor, 'Restore editor width').click();
  await expect.poll(() => editor.evaluate(element => element.offsetWidth)).toBe(width);
  await expect(addressField).toHaveValue('Draft address');
  await addressField.fill('42 Market Street');
  await button(line(editor), 'Remove item').click();
  await total(editor, '3,000.00');
  await button(editor, 'Save all changes').click();
  await expect(editor).toHaveCount(0);
  await expect(page.getByRole('row').filter({ hasText: '3,000.00' })).toBeVisible();
});

test('keeps the seller draft while creating and editing an order in its tab', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(sellers);
  const sellerRow = page.getByRole('row').filter({ hasText: sellerName });
  await sellerRow.getByRole('link', { name: 'Edit', exact: true }).click();
  const seller = page.locator('dialog.flint-editor-dialog').getByRole('textbox', { name: 'Seller', exact: true });
  await seller.fill('Unsaved seller');
  await page.getByRole('tab', { name: /^Orders \(/ }).click();
  const panel = page.locator('.flint-relation:visible');
  await button(panel, 'Add record').click();
  const child = page.locator('dialog[data-related]');
  await expect(child.getByRole('combobox', { name: 'Seller' })).toHaveCount(0);
  await button(child, 'Add item').click();
  await choose(product(child), 'Cable Clip');
  await quantity(child).fill('7');
  await total(child, '1,400.00');
  await button(child, 'Save').click();
  await expect(child).toHaveCount(0);
  await button(panel.getByRole('row').filter({ hasText: '1,400.00' }), 'Edit').click();
  await expect(quantity(child)).toHaveValue('7');
  await expect(child.locator('[data-section-key]')).toHaveCount(0);
  await quantity(child).fill('8');
  await total(child, '1,600.00');
  await button(child, 'Save').click();
  await expect(panel.getByRole('row').filter({ hasText: '1,600.00' })).toBeVisible();
  await page.getByRole('tab', { name: 'General', exact: true }).click();
  await expect(seller).toHaveValue('Unsaved seller');
});

test('asks for confirmation if the catalog price changed after the preview', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(orders + '/create');
  await choose(page.getByRole('combobox', { name: 'Seller' }), sellerName);
  await button(page, 'Add item').click();
  await choose(product(page), 'Signal Lamp');
  await total(page, '2,500.00');
  const catalog = await page.context().newPage();
  await catalog.goto(products);
  await catalog.getByRole('row').filter({ hasText: 'Signal Lamp' }).getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(catalog).toHaveURL(/\/panel\/demo-products\/\d+\/edit$/);
  await catalog.getByLabel('Price', { exact: true }).fill('275025');
  await button(catalog, 'Save all changes').click();
  await expect(catalog).toHaveURL(new RegExp(products + '$'));
  await catalog.close();
  await button(page, 'Save').click();
  await expect(line(page)).toContainText('The price changed.');
  await expect(page.locator('.flint-notification[data-type="warning"]')).toBeVisible();
  await total(page, '2,750.25');
  await expect(product(page)).toHaveValue('Signal Lamp');
  await button(page, 'Save').click();
  await expect(page.getByRole('row').filter({ hasText: '2,750.25' })).toBeVisible();
});

test('compares both versions of the order when another editor saves first', async ({ page }) => {
  await signInDirectory(page);
  const edit = orders + '/1/edit';
  await page.goto(edit);
  await quantity(page).fill('5');
  await total(page, '8,100.00');
  const other = await page.context().newPage();
  await other.goto(edit);
  await quantity(other).fill('4');
  await total(other, '6,600.00');
  await button(other, 'Save all changes').click();
  await expect(other).toHaveURL(new RegExp(orders + '$'));
  await other.close();

  await button(page, 'Save all changes').click();
  await expect(page.getByRole('heading', { name: 'Record changed' })).toBeVisible();
  await expect(button(page, 'Apply my changes')).toHaveCount(0);
  await expect(page.getByRole('heading', { name: 'Current value' })).toBeVisible();
  await expect(page.getByRole('heading', { name: 'Your change' })).toBeVisible();
  const versions = page.locator('.flint-conflict .flint-repeater');
  await expect(line(versions.filter({ hasText: '6,000.00' }))).toContainText('Desk Mat');
  await expect(line(versions.filter({ hasText: '7,500.00' }))).toContainText('Desk Mat');
  await expect(page.getByText('Reopen the record to edit the latest version.')).toBeVisible();
});

test('personal widget order and a default order view survive a status shortcut', async ({ page }) => {
  await signInDirectory(page);
  async function save(key, target) {
    const response = page.waitForResponse(r => r.url().endsWith('/settings/workspace') &&
      r.request().method() === 'POST' && r.request().postDataJSON().key === key);
    await target.click();
    expect((await response).status()).toBe(200);
  }
  const editor = page.locator('.flint-widget-editor');
  await editor.locator('summary').click();
  await button(editor, 'Move up · Orders by status').click();
  await save('dashboard', button(editor, 'Save'));
  await page.reload();
  const titles = page.locator('.flint-widget h2');
  await expect(titles.nth(4)).toHaveText('Orders by status');
  await expect(titles.nth(5)).toHaveText('Quick actions');

  await page.goto(orders + '?filter.status=draft');
  await button(page, 'Customize view').click();
  await page.getByRole('textbox', { name: 'View name' }).fill('Incoming');
  await save('grid:demo-orders', button(page, 'Save as new'));
  await save('grid:demo-orders', button(page, 'Make default'));
  await button(page, 'Done').click();
  const bar = page.getByRole('navigation', { name: 'Status' });
  await bar.getByRole('link', { name: 'All', exact: true }).click();
  await expect(page).toHaveURL(url => url.searchParams.get('view') === '~' && !url.searchParams.has('filter.status'));
  await page.reload();
  await expect(bar.getByRole('link', { name: 'All', exact: true })).toHaveAttribute('aria-current', 'page');
  await page.goto(orders);
  await expect(bar.getByRole('link', { name: 'Draft' })).toHaveAttribute('aria-current', 'page');
});
