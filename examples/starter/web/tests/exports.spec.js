import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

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

// Inspect actual downloads with an independent reader. The order sheet uses
// inline text cells for identifiers and codes, and numeric cells for totals.
function readRows(path, format) {
  return JSON.parse(execFileSync('python3', ['-c', `
import csv, json, sys, zipfile, xml.etree.ElementTree as ET
path, fmt = sys.argv[1:]
if fmt == 'csv':
    with open(path, encoding="utf-8-sig", newline="") as file:
        print(json.dumps(list(csv.reader(file))))
else:
    with zipfile.ZipFile(path) as archive:
        sheet = ET.fromstring(archive.read("xl/worksheets/sheet1.xml"))
        assert not sheet.findall(".//{*}f")
        print(json.dumps([["".join(c.itertext()) for c in row.findall("{*}c")]
                          for row in sheet.findall(".//{*}row")]))
`, path, format], { encoding: 'utf8' }));
}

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
  await expect(button(selection(page), 'CSV')).toBeDisabled();
  await expect(button(selection(page), 'XLSX')).toBeDisabled();
}

test('exports a cross-page selection in list order and reports only the number of skipped orders', async ({ page }, info) => {
  test.setTimeout(60_000);
  await page.goto(orders);
  const rows = await createOrders(page, 'pickup', 51, 76);
  const high = rows[0][0];
  const low = rows[25][0];
  await page.goto(orders + '?filter.fulfillment=pickup&filter.status=draft&sort=-total');
  const highBox = checkbox(page, 'Select record ' + high);
  await highBox.check();
  const bulk = page.getByRole('group', { name: 'Selected records', exact: true });
  await expect(bulk).toBeVisible();
  await startSelection(page);
  await expect(bulk).toBeHidden();
  await expect(highBox).not.toBeChecked();
  const toolbar = selection(page);
  const secondBox = checkbox(page, 'Select record ' + rows[1][0]);
  await secondBox.check();
  await button(toolbar, 'Exit').click();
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
  const empty = page.waitForResponse(response => new URL(response.url()).pathname === orders + '/export');
  await button(toolbar, 'CSV').click();
  expect((await empty).status()).toBe(409);
  await expect(toolbar).toContainText('No records are available. Refresh your selection.');
  await page.locator('#filter-status').selectOption('confirmed');
  await button(page, 'Apply filters').click();
  await expect(page).toHaveURL(/filter\.status=confirmed/);
  await expect(toolbar).toBeHidden();
  await startSelection(page);
  await checkbox(page, 'Select record ' + high).check();
  // The starter revalidates its session with a document reload on Back.
  await page.goBack();
  await expect(page).toHaveURL(/filter\.status=draft/);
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
  await page.getByRole('tab', { name: 'Members' }).click();
  const member = page.getByRole('region', { name: 'Members', exact: true }).getByText('flint-admin/2', { exact: true });
  await expect(button(page, 'Add member')).toBeVisible();
  if (!await member.count()) {
    await page.getByLabel('Member namespace', { exact: true }).fill('flint-admin');
    await page.getByLabel('Member subject', { exact: true }).fill('2');
    await button(page, 'Add member').click();
    await expect(member).toBeVisible();
  }
  await page.getByRole('tab', { name: 'Assignments' }).click();
  const assignments = page.getByRole('region', { name: 'Assigned roles' });
  await expect(assignments).toBeVisible();
  // The combined suite grants this disposable account update access in actions.spec.js.
  const operator = assignments.getByRole('listitem').filter({ hasText: 'Order operator · Entire panel' });
  if (await operator.count()) {
    await button(operator, 'Revoke role').click();
    await button(page.getByRole('dialog'), 'Revoke role').click();
    await expect(operator).toHaveCount(0);
  }
  await assignments.getByLabel('Member', { exact: true }).selectOption({ label: 'flint-admin/2' });
  await assignments.getByLabel('Role', { exact: true }).selectOption('reports');
  await assignments.getByLabel('Scope', { exact: true }).selectOption('panel');
  await button(assignments, 'Assign role').click();
  await expect(assignments.getByText('Order reports · Entire panel', { exact: true })).toBeVisible();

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
  await page.goto('/panel/access');
  await button(page, 'Create role').click();
  await page.getByLabel('Role ID').fill('reports');
  await page.getByLabel('Role name').fill('Order reports');
  for (const suffix of ['demo-orders.list', 'demo-orders.export', 'demo-sellers.list', 'demo-products.list']) {
    await page.getByRole('checkbox', { name: 'resource.' + suffix }).check();
  }
  await button(page, 'Save').click();
  await expect(page.getByRole('region', { name: 'Roles', exact: true })
    .getByRole('listitem').filter({ hasText: 'Order reports' })).toBeVisible();
  await checkReadOnlyExport(page, browser);
  // The editor reads committed roles, while the picker uses the locally
  // published access snapshot and loads it only once when opened.
  await expect.poll(async () => {
    const role = await page.request.get('/panel/access/preview?role=reports', { headers: { Accept: 'application/json' } });
    return role.status();
  }).toBe(200);
  await page.locator('.flint-account summary').click();
  await button(page, 'Role preview').click();
  const picker = page.getByRole('dialog', { name: 'Role preview' });
  await picker.getByRole('radio', { name: 'Order reports' }).check();
  await button(picker, 'Open preview').click();
  await expect(page).toHaveURL(/\/panel\/access\/preview\/view\/reports\//);
  const preview = page.url() + '/demo-orders';
  await page.goto(preview);
  await expect(page.locator('.flint-layout-notice')).toContainText('Role preview: Order reports');
  await expect(page.getByRole('heading', { name: 'Demo orders' })).toBeVisible();
  await expect(button(page, 'Export')).toHaveCount(0);
  const response = await page.request.post(preview + '/export', { form: { format: 'csv', _token: await csrf(page) } });
  expect(response.status()).toBe(403);
});
