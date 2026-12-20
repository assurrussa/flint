import { expect, test } from '@playwright/test';
import { grantOrderReports, previewOrderReports, readRows, signInDirectory } from './support.js';

const orders = '/panel/demo-orders';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const checkbox = (scope, name) => scope.getByRole('checkbox', { name, exact: true });
const csrf = page => page.locator('meta[name="csrf-token"]').getAttribute('content');
const selection = page => page.getByRole('group', { name: 'Export selected records' });

// Actions, exports and history share the starter's login throttle. Keep each
// browser context isolated and reuse only the owner's initial session cookies.
let ownerCookies;
test.beforeEach(async ({ page }) => {
  if (ownerCookies) {
    await page.context().addCookies(ownerCookies);
  } else {
    await signInDirectory(page);
    ownerCookies = await page.context().cookies();
  }
});

async function downloadRows(page, scope, format) {
  const pending = page.waitForEvent('download');
  await button(scope, format.toUpperCase()).click();
  const download = await pending;
  expect(download.suggestedFilename()).toBe('demo-orders.' + format);
  return readRows(await download.path(), format);
}

async function createOrders(page, fulfillment, first, last) {
  const headers = { Accept: 'application/json', 'X-CSRF-TOKEN': await csrf(page) };
  const rows = [];
  for (let quantity = first; quantity <= last; quantity++) {
    const response = await page.request.post(orders, { headers, data: {
      values: { seller: '1', fulfillment, ...(fulfillment === 'delivery' && { address: 'Private destination' }) },
      repeaters: { items: [{ values: { product: '2', quantity: String(quantity) }, expected: { price: '20000' } }] },
    } });
    expect(response.status()).toBe(200);
    const { recordId } = await response.json();
    rows.unshift([String(recordId), 'draft', fulfillment, String(quantity * 20000)]);
  }
  return rows;
}

test('exports every page of filtered orders and logs each generated file once', async ({ page }, info) => {
  test.setTimeout(60_000);
  await test.step('wait for applied filters before offering a download', () => checkPendingFilters(page));
  const rows = await createOrders(page, 'delivery', 1, 27);
  const listURL = orders + '?filter.fulfillment=delivery&sort=-total&page=2';
  await page.goto(listURL);
  await expect(page.locator('.flint-record-badge')).toHaveCount(2);
  const missingToken = await page.request.post(orders + '/export', { form: { format: 'csv' } });
  expect(missingToken.status()).toBe(419);

  for (const format of ['csv', 'xlsx']) {
    const trigger = button(page, 'Export');
    const menu = page.getByRole('form', { name: 'Export' });
    if (format === 'xlsx') {
      await page.setViewportSize({ width: 390, height: 844 });
      await button(page, 'More tools').click();
      await trigger.press('Enter');
      await page.keyboard.press('Tab');
      await expect(button(menu, 'CSV')).toBeFocused();
      await page.keyboard.press('Escape');
      await expect(menu).toBeHidden();
      await expect(trigger).toBeFocused();
      const grid = page.locator('.flint-list .datagrid-scroll');
      expect(await grid.evaluate(scroller => {
        const text = document.createRange();
        const broken = [];
        for (const header of scroller.querySelectorAll('th[data-grid-column]')) {
          const label = header.querySelector('button') ?? header;
          const word = [...label.childNodes].find(node => node.nodeType === Node.TEXT_NODE && node.textContent.trim());
          text.selectNodeContents(word);
          if (text.getClientRects().length !== 1) broken.push(header.dataset.gridColumn);
        }
        return { broken, canScroll: scroller.scrollWidth > scroller.clientWidth,
          pageFits: document.documentElement.scrollWidth <= window.innerWidth };
      })).toEqual({ broken: [], canScroll: true, pageFits: true });
    }
    await trigger.click();
    await expect(menu).toBeInViewport();
    expect(await menu.evaluate(form => {
      const { left, right } = form.getBoundingClientRect();
      return left >= 0 && right <= window.innerWidth && form.scrollWidth <= form.clientWidth;
    })).toBe(true);
    await expect(menu).toContainText('All matching records');
    const action = new URL(await menu.getAttribute('action'), page.url());
    expect(action.pathname).toBe(orders + '/export');
    expect(action.searchParams.get('filter.fulfillment')).toBe('delivery');
    expect(action.searchParams.get('sort')).toBe('-total');
    expect(action.searchParams.has('page')).toBe(false);
    const path = info.outputPath('export-' + format + '.png');
    await page.screenshot({ path, animations: 'disabled' });
    await info.attach('export-' + format, { path, contentType: 'image/png' });
    expect(await downloadRows(page, menu, format)).toEqual([['id', 'status', 'fulfillment', 'total'], ...rows]);
    await expect(menu).toBeHidden();
    await expect(page).toHaveURL(listURL);
  }

  await page.goto('/panel/audit-log?resource=demo-orders&outcome=success');
  const events = page.getByRole('table', { name: 'Audit log' });
  for (const format of ['CSV', 'XLSX']) {
    await expect(events.getByText('Export · ' + format + ' · 27 records', { exact: true })).toHaveCount(1);
  }
  await expect(events).not.toContainText('Private destination');

  await page.goto(listURL);
  await button(page, 'Customize view').click();
  const view = page.getByRole('dialog', { name: 'Customize view' });
  await checkbox(view, 'Fulfillment').uncheck();
  await button(view, 'Done').click();
  await button(page, 'More tools').click();
  await button(page, 'Export').click();
  const menu = page.getByRole('form', { name: 'Export' });
  await button(menu, 'Configure columns').click();
  const columns = page.getByRole('dialog', { name: 'Export columns' });
  await expect(button(columns, 'Close')).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(button(page, 'Export')).toBeFocused();
  await page.keyboard.press('Enter');
  await button(menu, 'Configure columns').press('Enter');
  await expect(checkbox(columns, 'Seller')).toHaveCount(0);
  await button(columns, 'As in table').click();
  await expect(checkbox(columns, 'Fulfillment')).not.toBeChecked();
  await button(columns, 'Apply').click();
  expect(await downloadRows(page, menu, 'csv')).toEqual([
    ['id', 'status', 'total'], ...rows.map(([id, status, , total]) => [id, status, total]),
  ]);
  await button(page, 'Customize view').click();
  await button(view, 'Reset layout').click();
  await button(view, 'Done').click();
});

async function startSelection(page) {
  await button(page, 'Export').click();
  await button(page.getByRole('form', { name: 'Export' }), 'Select records').click();
  await expect(selection(page)).toContainText('Selected 0 of 500');
  await expect(selection(page)).toContainText('Choose records in the table to enable downloads.');
  await expect(button(selection(page), 'CSV')).toBeDisabled();
  await expect(button(selection(page), 'XLSX')).toBeDisabled();
}

test('orders remember the narrow layout without changing the full desktop table', async ({ page }, info) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(orders);
  const switcher = page.getByRole('group', { name: 'Record layout' });
  const saveMode = async (label, value) => {
    const saved = page.waitForResponse(response => response.url().endsWith('/settings/workspace') &&
      response.request().method() === 'POST' && response.request().postDataJSON().key === 'grid:demo-orders');
    await button(switcher, label).click();
    const response = await saved;
    expect(response.ok()).toBe(true);
    expect((await response.json()).value.narrowMode).toBe(value);
  };
  await expect(button(switcher, 'Table')).toHaveAttribute('aria-pressed', 'true');
  await saveMode('Summary', 'summary');
  await page.reload();
  await expect(button(switcher, 'Summary')).toHaveAttribute('aria-pressed', 'true');
  await expect(page.locator('.datagrid-summary > li').first()).toBeVisible();
  await page.screenshot({ path: info.outputPath('orders-summary.png'), animations: 'disabled' });
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect(switcher).toBeHidden();
  await expect(page.locator('.datagrid-table')).toBeVisible();
  await page.setViewportSize({ width: 390, height: 844 });
  await saveMode('Table', 'table');
});

test('exports a cross-page selection in list order and reports only the number of skipped orders', async ({ page }, info) => {
  test.setTimeout(60_000);
  await page.goto(orders);
  const rows = await createOrders(page, 'pickup', 51, 76);
  const high = rows[0][0];
  const low = rows[25][0];
  await page.goto(orders + '?filter.fulfillment=pickup&filter.status=draft&sort=-total');
  const highBox = checkbox(page, 'Select record ' + high);
  await highBox.check();
  const desktop = page.viewportSize();
  await page.setViewportSize({ width: 390, height: 844 });
  const mode = page.getByRole('group', { name: 'Record layout' });
  await button(mode, 'Summary').click();
  await expect(highBox).toBeChecked();
  const first = page.locator('.datagrid-summary > li').first();
  await expect(first.locator('dt:visible')).toHaveText(['ID', 'Status', 'Total']);
  await first.locator('summary').click();
  await expect(first.locator('dt:visible')).toContainText(['Seller', 'Fulfillment']);
  await page.setViewportSize(desktop);
  await expect(mode).toBeHidden();
  await expect(highBox).toBeChecked();
  await page.setViewportSize({ width: 390, height: 844 });
  await expect(button(mode, 'Summary')).toHaveAttribute('aria-pressed', 'true');
  await button(mode, 'Table').click();
  await page.setViewportSize(desktop);
  await expect(highBox).toBeChecked();
  const bulk = page.getByRole('group', { name: 'Selected records', exact: true });
  await expect(bulk).toBeVisible();
  await startSelection(page);
  await expect(bulk).toBeHidden();
  await expect(highBox).not.toBeChecked();
  const toolbar = selection(page);
  const secondBox = checkbox(page, 'Select record ' + rows[1][0]);
  await secondBox.check();
  await page.setViewportSize({ width: 390, height: 844 });
  await button(toolbar, 'Exit').click();
  await expect(button(page, 'Export')).toBeFocused();
  await expect(button(page, 'More tools')).toHaveAttribute('aria-expanded', 'true');
  await page.setViewportSize(desktop);
  await expect(bulk).toBeVisible();
  await expect(highBox).toBeChecked();
  await expect(secondBox).not.toBeChecked();
  await startSelection(page);
  const all = checkbox(page, 'Select all on this page');
  await all.check();
  await expect(toolbar).toContainText('Selected 25 of 500');
  await all.uncheck();
  await highBox.check();
  await page.getByRole('link', { name: 'Next', exact: true }).click();
  await checkbox(page, 'Select record ' + low).check();
  await expect(toolbar).toContainText('Selected 2 of 500');
  // Reapplying unchanged filters resets pagination and remounts the list.
  await button(page, 'Filters 2').click();
  await button(page, 'Apply filters').click();
  await expect(highBox).toBeChecked();
  await expect(toolbar).toContainText('Selected 2 of 500');
  await page.getByRole('link', { name: 'Next', exact: true }).click();
  await expect(checkbox(page, 'Select record ' + low)).toBeChecked();
  await page.getByRole('link', { name: 'Previous', exact: true }).click();
  await expect(highBox).toBeChecked();
  await button(page.getByRole('columnheader', { name: 'ID', exact: true }), 'ID').click();
  await expect(page).toHaveURL(/[?&]sort=id(?:&|$)/);
  await expect(toolbar).toContainText('Selected 2 of 500');

  await page.setViewportSize({ width: 390, height: 844 });
  await button(toolbar, 'Columns (4)').click();
  const columns = page.getByRole('dialog', { name: 'Export columns' });
  const moveUp = button(columns, 'Move Fulfillment up');
  await moveUp.press('Enter');
  await expect(moveUp).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(moveUp).toBeDisabled();
  await expect(button(columns, 'Move Fulfillment down')).toBeFocused();
  for (const key of ['ID', 'Status', 'Fulfillment', 'Total']) await checkbox(columns, key).uncheck();
  await expect(button(columns, 'Apply')).toBeDisabled();
  await button(columns, 'Defaults').click();
  await checkbox(columns, 'Fulfillment').uncheck();
  await checkbox(columns, 'Total').uncheck();
  await button(columns, 'Move Status up').click();
  await expect(columns.locator('.flint-export-summary')).toContainText('Columns in file · 2 of 4');
  await expect(columns.locator('.flint-export-summary')).toContainText('Status, ID');
  expect(await columns.evaluate(dialog => dialog.scrollWidth <= dialog.clientWidth)).toBe(true);
  await button(columns, 'Apply').click();
  await expect(button(toolbar, 'Columns (2)')).toBeVisible();
  await page.screenshot({ path: info.outputPath('selected-export-mobile.png'), animations: 'disabled' });
  for (const format of ['csv', 'xlsx']) {
    expect(await downloadRows(page, toolbar, format)).toEqual([['status', 'id'], ['draft', low], ['draft', high]]);
    await expect(toolbar).toContainText('Selected 2 of 500');
  }

  // Another request moves each order out of the applied draft filter.
  async function confirm(id) {
    const response = await page.request.post(orders + '/' + id + '/actions/confirm', {
      headers: { Accept: 'application/json', 'X-CSRF-TOKEN': await csrf(page) },
      data: { revision: '1', confirmed: true },
    });
    expect(response.status()).toBe(200);
  }
  await confirm(high);
  expect(await downloadRows(page, toolbar, 'csv')).toEqual([['status', 'id'], ['draft', low]]);
  await expect(toolbar).toContainText('Exported 1 of 2. Skipped 1.');
  await expect(toolbar).toContainText('Selected 2 of 500');
  await confirm(low);
  const downloads = [];
  page.on('download', file => downloads.push(file.suggestedFilename()));
  const shortcuts = page.locator('.flint-filter-links');
  const release = Promise.withResolvers();
  await page.route(url => url.pathname === orders + '/export', async route => {
    await release.promise;
    await route.continue();
  }, { times: 1 });
  const empty = page.waitForResponse(response => new URL(response.url()).pathname === orders + '/export');
  try {
    await button(toolbar, 'CSV').click();
    await expect(shortcuts).toHaveJSProperty('inert', true);
  } finally {
    release.resolve();
  }
  expect((await empty).status()).toBe(409);
  await expect(shortcuts).toHaveJSProperty('inert', false);
  await expect(toolbar).toContainText('No records are available. Refresh your selection.');
  await button(page, 'Filters 2').click();
  await page.locator('#filter-status').selectOption('confirmed');
  await button(page, 'Apply filters').click();
  await expect(page).toHaveURL(/filter\.status=confirmed/);
  await expect(toolbar).toBeHidden();
  await button(page, 'More tools').click();
  await startSelection(page);
  await checkbox(page, 'Select record ' + high).check();
  // The starter revalidates its session with a document reload on Back.
  await page.goBack();
  await expect(page).toHaveURL(/filter\.status=draft/);
  await button(page, 'More tools').click();
  await expect(button(page, 'Export')).toBeVisible();
  await expect(toolbar).toBeHidden();
  await startSelection(page);
  await button(toolbar, 'Exit').click();
  await expect(button(page, 'Export')).toBeVisible();
  expect(downloads).toEqual([]);

  await page.goto('/panel/audit-log?resource=demo-orders&outcome=success');
  await expect(page.getByRole('table', { name: 'Audit log' })
    .getByText('Export · CSV · 1 record · Skipped 1', { exact: true })).toHaveCount(1);
});

async function checkPendingFilters(page) {
  await page.goto(orders);
  const trigger = button(page, 'Export');
  const form = page.locator('form.flint-list-export');
  await expect(trigger).toBeEnabled();
  await expect(form).toHaveAttribute('action', orders + '/export');

  const release = Promise.withResolvers();
  await page.route(url => url.pathname === orders && url.searchParams.get('filter.status') === 'draft', async route => {
    await release.promise;
    await route.continue();
  }, { times: 1 });
  await button(page, 'Filters').click();
  await page.locator('#filter-status').selectOption('draft');
  await button(page, 'Apply filters').click();
  try {
    await expect(trigger).toBeDisabled();
    await expect(form.locator('button[value="csv"]')).toBeDisabled();
    await expect(form.locator('button[value="xlsx"]')).toBeDisabled();
  } finally {
    release.resolve();
  }
  await expect(form).toHaveAttribute('action', orders + '/export?filter.status=draft');
  await expect(trigger).toBeEnabled();
  await trigger.click();
  await expect(button(form, 'CSV')).toBeEnabled();
}

async function checkReadOnlyExport(page, browser) {
  const [row] = await createOrders(page, 'pickup', 7, 7);
  const reader = await browser.newPage({ baseURL: new URL(page.url()).origin });
  try {
    await signInDirectory(reader, 'directory-member@example.test');
    await reader.goto(orders + '?sort=-id');
    await expect(button(reader, 'Export')).toBeVisible();
    await expect(reader.getByRole('link', { name: 'Edit', exact: true })).toHaveCount(0);
    const box = checkbox(reader, 'Select record ' + row[0]);
    await expect(box).toHaveCount(0);
    await startSelection(reader);
    await box.check();
    expect(await downloadRows(reader, selection(reader), 'csv')).toEqual([['id', 'status', 'fulfillment', 'total'], row]);
  } finally {
    await reader.close();
  }
}

test('a read-only member can export orders while role preview blocks the same permission', async ({ page, browser }) => {
  await grantOrderReports(page);
  await checkReadOnlyExport(page, browser);
  const preview = await previewOrderReports(page);
  const response = await page.request.post(preview + '/export', { form: { format: 'csv', _token: await csrf(page) } });
  expect(response.status()).toBe(403);
});
