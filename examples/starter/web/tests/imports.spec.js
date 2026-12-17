import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const products = '/panel/demo-products';
const endpoint = products + '/import/preview';
const applyEndpoint = products + '/import/apply';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

// Generate a single-sheet workbook independently of Flint, with a deliberate gap
// before the invalid row and a text identifier whose leading zeroes must survive.
function workbook(seller = 'Missing seller') {
  return execFileSync('python3', ['-c', `
import io, sys, zipfile
data = io.BytesIO()
records = [
    (1, ['sku', 'price', 'seller', 'name']),
    (2, ['0012', 900, 'Northwind Works', 'Pocket light']),
    (7, ['0024', 1200, sys.argv[1], 'Standing light']),
]
def cell(value):
    if isinstance(value, int):
        return f'<c><v>{value}</v></c>'
    return f'<c t="inlineStr"><is><t>{value}</t></is></c>'
rows = ''.join(f'<row r="{n}">' + ''.join(map(cell, values)) + '</row>' for n, values in records)
with zipfile.ZipFile(data, 'w', zipfile.ZIP_DEFLATED) as book:
    book.writestr('[Content_Types].xml', '<Types/>')
    book.writestr('_rels/.rels', '<Relationships><Relationship Id="doc" Type="x/officeDocument" Target="/xl/workbook.xml"/></Relationships>')
    book.writestr('xl/workbook.xml', '<workbook xmlns:r="relationships"><sheets><sheet name="Products" r:id="rows"/></sheets></workbook>')
    book.writestr('xl/_rels/workbook.xml.rels', '<Relationships><Relationship Id="rows" Type="x/worksheet" Target="worksheets/sheet1.xml"/></Relationships>')
    book.writestr('xl/worksheets/sheet1.xml', '<worksheet><sheetData>' + rows + '</sheetData></worksheet>')
sys.stdout.buffer.write(data.getvalue())
`, seller]);
}

async function preview(page, action) {
  const pending = page.waitForResponse(response => response.url().endsWith(endpoint) && response.request().method() === 'POST');
  await action();
  const response = await pending;
  expect(response.status()).toBe(200);
  expect(response.headers()['cache-control']).toContain('no-store');
  return response.json();
}

test('preview maps a CSV again without changing the catalogue, URL or browser history', async ({ page }, info) => {
  await page.setViewportSize({ width: 1440, height: 950 });
  await signInDirectory(page);
  const list = products + '?filter.search=DEMO-LAMP';
  await page.goto(list);
  const props = async () => JSON.parse(await page.locator('script[data-page]').first().textContent()).props;
  const before = await props();
  expect(before.importPreviewUrl).toBe(endpoint);
  expect(before.importApplyUrl).toBe(applyEndpoint);
  const file = { name: 'products.csv', mimeType: 'text/csv', buffer: Buffer.from([
    'sku,Item title,price,seller,Other title',
    'DEMO-LAMP,Revised light,30000,Northwind Works,Alternate light',
    'LED-2,Preview only,90000,Northwind Works,Alternate shade',
    'UNKNOWN,Desk Mat,120,Northwind Works,New mat',
    'BAD,Wrong price,-1,Northwind Works,Invalid cost',
  ].join('\n')) };
  const denied = await page.request.post(endpoint, { multipart: { format: 'csv', file } });
  expect(denied.status()).toBe(419);

  const trigger = button(page, 'Import');
  await trigger.press('Enter');
  const dialog = page.getByRole('dialog', { name: 'Import preview' });
  const input = dialog.locator('input[type=file]');
  const step = dialog.getByRole('list', { name: 'Import steps' }).locator('[aria-current=step]');
  await expect(step).toHaveText('File');
  await preview(page, () => input.setInputFiles({ ...file, buffer: Buffer.from('name,price,sku\nLamp,100,01') }));
  await expect(dialog.getByRole('alert')).toContainText('Choose a file with at least 4 columns');
  await expect(dialog.getByRole('combobox').first()).toBeDisabled();
  const initial = await preview(page, () => input.setInputFiles(file));
  await expect(dialog.getByRole('alert')).toHaveCount(0);
  expect(initial.ready).toBe(false);
  expect(initial.mapping).toEqual({ sku: 1, price: 3, seller: 4 });
  const mapping = dialog.getByRole('combobox', { name: 'Product', exact: true });
  await expect(step).toHaveText('Mapping');
  await expect(mapping).toHaveAttribute('aria-invalid', 'true');
  const check = button(dialog, 'Preview');
  await expect(check).toBeDisabled();
  await mapping.selectOption('2');
  const result = await preview(page, () => check.click());
  expect(result).toMatchObject({ ready: true, total: 4, create: 1, update: 1, conflicts: 1, invalid: 1 });
  await expect(step).toHaveText('Review');
  await expect(button(dialog, 'Apply import')).toHaveCount(0);
  const table = dialog.getByRole('table', { name: 'Preview rows' });
  const row = name => table.getByRole('row').filter({ hasText: name });
  await expect(row('Revised light')).toContainText('Update');
  await expect(row('Preview only')).toContainText('Create');
  await expect(row('Desk Mat')).toContainText('Conflict');
  await expect(row('Wrong price')).toContainText('Invalid');
  await info.attach('csv-preview', { body: await page.screenshot({ animations: 'disabled' }), contentType: 'image/png' });
  await dialog.getByRole('checkbox', { name: 'Only rows with issues' }).check();
  await expect(row('Revised light')).toHaveCount(0);
  await expect(row('Desk Mat')).toBeVisible();
  await mapping.selectOption('5');
  await expect(table).toHaveCount(0);
  await preview(page, () => check.click());
  await expect(row('Alternate light')).toContainText('Update');
  await expect(row('Revised light')).toHaveCount(0);
  // Rotation can move the desktop trigger into the compact tools group.
  await page.setViewportSize({ width: 390, height: 844 });
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
  await expect(button(page, 'More tools')).toHaveAttribute('aria-expanded', 'true');
  await expect(page).toHaveURL(list);
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain('Alternate light');
  await page.reload();
  expect((await props()).rows).toEqual(before.rows);
  await page.goto(products + '?filter.search=LED-2');
  expect((await props()).rows).toEqual([]);
});

test('XLSX preview preserves worksheet row numbers and text SKU on mobile', async ({ page }, info) => {
  await signInDirectory(page);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(products);
  await expect(button(page, 'Import')).toBeHidden();
  await button(page, 'More tools').click();
  await button(page, 'Import').click();
  const dialog = page.getByRole('dialog', { name: 'Import preview' });
  const input = dialog.locator('input[type=file]');
  const result = await preview(page, () => input.setInputFiles({
    name: 'products.xlsx', mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', buffer: workbook(),
  }));
  expect(result).toMatchObject({ ready: true, total: 2, create: 1, invalid: 1 });
  await expect(dialog.getByRole('table', { name: 'Preview rows' })).toContainText('0012');
  const issues = dialog.getByRole('table', { name: 'Row errors' });
  await dialog.getByRole('button', { name: /^View errors/ }).click();
  await expect(dialog.getByRole('region', { name: 'Row errors' })).toBeFocused();
  await expect(issues.getByRole('rowheader', { name: '7', exact: true })).toBeVisible();
  await expect(issues).toContainText('Seller');
  await issues.scrollIntoViewIfNeeded();
  await expect.poll(() => dialog.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0);
  await info.attach('xlsx-mobile', { body: await page.screenshot({ animations: 'disabled' }), contentType: 'image/png' });
  await button(dialog, 'Close').click();
  await button(page, 'Import').click();
  await expect(input).toHaveValue('');
  await expect(issues).toHaveCount(0);
  const checked = await preview(page, () => input.setInputFiles({
    name: 'products.xlsx', mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
    buffer: workbook('Northwind Works'),
  }));
  expect(checked.create).toBe(2);
  await button(dialog, 'Apply import').click();
  const confirmation = page.getByRole('dialog', { name: 'Apply import?' });
  await expect.poll(() => confirmation.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0);
  await button(confirmation, 'Apply import').click();
  const report = page.getByRole('dialog', { name: 'Import report' });
  await expect(report.locator('[aria-current=step]')).toHaveText('Results');
  await expect(report.getByRole('rowheader', { name: '7', exact: true })).toBeVisible();
  await expect(report.getByRole('cell', { name: 'Created' })).toHaveCount(2);
  await expect.poll(() => report.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0);
  await info.attach('xlsx-mobile-report', { body: await page.screenshot({ animations: 'disabled' }), contentType: 'image/png' });
  await button(report, 'Close').click();
  await expect(page.getByRole('row').filter({ hasText: 'Pocket light' })).toContainText('0012');
});

test('CSV applies only after confirmation and retrieves the full report after a lost response', async ({ page }, info) => {
  await signInDirectory(page);
  const list = products + '?filter.search=IMPORTED-100';
  await page.goto(list);
  const trigger = button(page, 'Import');
  await trigger.click();
  const dialog = page.getByRole('dialog', { name: 'Import preview' });
  const confirm = page.getByRole('dialog', { name: 'Apply import?' });
  const report = page.getByRole('dialog', { name: 'Import report' });
  const input = dialog.locator('input[type=file]');
  const lines = Array.from({ length: 26 }, (_, i) => 'Imported item ' + i + ',IMPORTED-' + (100 + i) + ',99,Northwind Works');
  const file = { name: 'catalog.csv', mimeType: 'text/csv', buffer: Buffer.from(['Item title,sku,price,seller', ...lines].join('\n')) };
  const denied = await page.request.post(applyEndpoint, { multipart: { format: 'csv', file } });
  expect(denied.status()).toBe(419);
  await preview(page, () => input.setInputFiles(file));
  const mapping = dialog.getByRole('combobox', { name: 'Product', exact: true });
  await mapping.selectOption('1');
  const checked = await preview(page, () => button(dialog, 'Preview').click());
  expect(checked.confirmation).toBeTruthy();
  await button(dialog, 'Apply import').click();
  await expect(confirm).toContainText('Create 26 · Update 0');
  await button(confirm, 'Cancel').click();
  await expect(button(dialog, 'Apply import')).toBeFocused();
  await mapping.selectOption('0');
  await expect(button(dialog, 'Apply import')).toHaveCount(0);
  await mapping.selectOption('1');
  const remapped = await preview(page, () => button(dialog, 'Preview').click());
  expect(remapped.create).toBe(26);

  // The server commits, but its response never reaches the shared controller.
  let committed;
  await page.route('**' + applyEndpoint, async route => {
    const response = await route.fetch();
    expect(response.status()).toBe(200);
    committed = await response.json();
    await route.abort();
  }, { times: 1 });
  await button(dialog, 'Apply import').click();
  await button(confirm, 'Apply import').click();
  await expect(dialog.getByRole('alert')).toContainText('The import result is unknown');
  await expect(mapping).toBeDisabled();
  await expect(input).toBeDisabled();
  const retry = page.waitForResponse(response => response.url().endsWith(applyEndpoint));
  await button(dialog, 'Retry').click();
  const response = await retry;
  expect(response.headers()['cache-control']).toContain('no-store');
  expect(await response.json()).toEqual(committed);
  expect(committed).toMatchObject({ total: 26, created: 26, updated: 0, unchanged: 0 });
  await expect(report.getByRole('rowheader')).toHaveCount(25);
  await button(report, 'Next').click();
  await expect(report.getByRole('rowheader')).toHaveText('27');
  await expect(report.getByRole('cell', { name: 'Created' })).toBeVisible();
  await button(report, 'Previous').click();
  await expect(report.getByRole('rowheader')).toHaveCount(25);
  await info.attach('csv-report', { body: await page.screenshot({ animations: 'disabled' }), contentType: 'image/png' });
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toContain(remapped.confirmation);
  await button(report, 'Close').click();
  await expect(page.getByRole('row').filter({ hasText: 'IMPORTED-100' })).toContainText('Imported item 0');
  await expect(page).toHaveURL(list);

  await trigger.click();
  const update = await preview(page, () => input.setInputFiles({
    ...file, buffer: Buffer.from(['name,sku,price,seller', 'Renamed product,IMPORTED-100,200,Northwind Works', lines[1]].join('\n')),
  }));
  expect(update.update).toBe(2);
  await button(dialog, 'Apply import').click();
  await expect(confirm).toContainText('Create 0 · Update 2');
  await button(confirm, 'Apply import').click();
  await expect(report.getByRole('cell')).toHaveText(['Updated', 'Unchanged']);
  await page.keyboard.press('Escape');
  await expect(page.getByRole('row').filter({ hasText: 'IMPORTED-100' })).toContainText('Renamed product');
  await expect(page).toHaveURL(list);
});

test('a competing import invalidates the prior forecast until a new preview', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(products);
  await button(page, 'Import').click();
  const dialog = page.getByRole('dialog', { name: 'Import preview' });
  const file = { name: 'new.csv', mimeType: 'text/csv',
    buffer: Buffer.from('name,sku,price,seller\nConcurrent lamp,CONCURRENT-1,900,Northwind Works') };
  const checked = await preview(page, () => dialog.locator('input[type=file]').setInputFiles(file));
  expect(checked.create).toBe(1);
  await button(dialog, 'Apply import').click();
  const headers = { 'X-CSRF-Token': await page.locator('meta[name="csrf-token"]').getAttribute('content') };
  const multipart = { format: 'csv', file };
  const competing = await page.request.post(endpoint, { headers, multipart });
  const { mapping, confirmation } = await competing.json();
  const applied = await page.request.post(applyEndpoint, {
    headers, multipart: { ...multipart, mapping: JSON.stringify(mapping), confirmation },
  });
  expect(applied.status()).toBe(200);
  const race = page.waitForResponse(response => response.url().endsWith(applyEndpoint));
  await button(page.getByRole('dialog', { name: 'Apply import?' }), 'Apply import').click();
  expect((await race).status()).toBe(409);
  const current = page.getByRole('dialog', { name: /^Import (preview|report)$/ });
  await expect(current.getByRole('alert')).toBeVisible();
  await expect(button(current, 'Apply import')).toHaveCount(0);
  const fresh = await preview(page, () => button(current, 'Preview').click());
  expect(fresh).toMatchObject({ create: 0, update: 1 });
  await expect(button(dialog, 'Apply import')).toBeEnabled();
});
