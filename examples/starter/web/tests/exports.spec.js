import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const orders = '/panel/demo-orders';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const csrf = page => page.locator('meta[name="csrf-token"]').getAttribute('content');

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

test('exports every page of filtered orders and logs each generated file once', async ({ page }, info) => {
  test.setTimeout(60_000);
  await signInDirectory(page);
  await test.step('wait for applied filters before offering a download', () => checkPendingFilters(page));
  const headers = { Accept: 'application/json', 'X-CSRF-TOKEN': await csrf(page) };
  const rows = [];
  for (let quantity = 1; quantity <= 27; quantity++) {
    const response = await page.request.post(orders, { headers, data: {
      values: { seller: '1', fulfillment: 'delivery', address: 'Private destination' },
      repeaters: { items: [{ values: { product: '2', quantity: String(quantity) }, expected: { price: '20000' } }] },
    } });
    expect(response.status()).toBe(200);
    const { recordId } = await response.json();
    rows.unshift([String(recordId), 'draft', 'delivery', String(quantity * 20000)]);
  }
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
    const pending = page.waitForEvent('download');
    await button(menu, format.toUpperCase()).click();
    const download = await pending;
    expect(download.suggestedFilename().endsWith('.' + format)).toBe(true);
    expect(readRows(await download.path(), format)).toEqual([['id', 'status', 'fulfillment', 'total'], ...rows]);
    await expect(menu).toBeHidden();
    await expect(page).toHaveURL(listURL);
  }

  await page.goto('/panel/audit-log?resource=demo-orders&outcome=success');
  const events = page.getByRole('table', { name: 'Audit log' });
  for (const format of ['CSV', 'XLSX']) {
    await expect(events.getByText('Export · ' + format + ' · 27 records', { exact: true })).toHaveCount(1);
  }
  await expect(events).not.toContainText('Private destination');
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

test('role preview disables exports even for a role with export permission', async ({ page }) => {
  await signInDirectory(page);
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
