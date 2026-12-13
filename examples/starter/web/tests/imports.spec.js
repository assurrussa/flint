import { execFileSync } from 'node:child_process';
import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const products = '/panel/demo-products';
const endpoint = products + '/import/preview';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

// Generate a single-sheet workbook independently of Flint, with a deliberate gap
// before the invalid row and a text identifier whose leading zeroes must survive.
function workbook() {
  return execFileSync('python3', ['-c', `
import io, sys, zipfile
data = io.BytesIO()
records = [
    (1, ['sku', 'price', 'seller', 'name']),
    (2, ['0012', 900, 'Northwind Works', 'Pocket light']),
    (7, ['0024', 1200, 'Missing seller', 'Standing light']),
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
`]);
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
  await preview(page, () => input.setInputFiles({ ...file, buffer: Buffer.from('name,price,sku\nLamp,100,01') }));
  await expect(dialog.getByRole('alert')).toContainText('Choose a file with at least 4 columns');
  await expect(dialog.getByRole('combobox').first()).toBeDisabled();
  const initial = await preview(page, () => input.setInputFiles(file));
  await expect(dialog.getByRole('alert')).toHaveCount(0);
  expect(initial.ready).toBe(false);
  expect(initial.mapping).toEqual({ sku: 1, price: 3, seller: 4 });
  const mapping = dialog.getByRole('combobox', { name: 'Product', exact: true });
  const check = button(dialog, 'Preview');
  await expect(check).toBeDisabled();
  await mapping.selectOption('2');
  const result = await preview(page, () => check.click());
  expect(result).toMatchObject({ ready: true, total: 4, create: 1, update: 1, conflicts: 1, invalid: 1 });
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
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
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
  await button(page, 'Import').click();
  const dialog = page.getByRole('dialog', { name: 'Import preview' });
  const input = dialog.locator('input[type=file]');
  const result = await preview(page, () => input.setInputFiles({
    name: 'products.xlsx', mimeType: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', buffer: workbook(),
  }));
  expect(result).toMatchObject({ ready: true, total: 2, create: 1, invalid: 1 });
  await expect(dialog.getByRole('table', { name: 'Preview rows' })).toContainText('0012');
  const issues = dialog.getByRole('table', { name: 'Row errors' });
  await expect(issues.getByRole('rowheader', { name: '7', exact: true })).toBeVisible();
  await expect(issues).toContainText('Seller');
  await issues.scrollIntoViewIfNeeded();
  await expect.poll(() => dialog.evaluate(el => el.scrollWidth - el.clientWidth)).toBe(0);
  await info.attach('xlsx-mobile', { body: await page.screenshot({ animations: 'disabled' }), contentType: 'image/png' });
  await button(dialog, 'Close').click();
  await button(page, 'Import').click();
  await expect(input).toHaveValue('');
  await expect(issues).toHaveCount(0);
});
