import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect } from '@playwright/test';

export const hostHeading = 'Flint example host';

export function visitCategoriesWith(page, change) {
  return visitListWith(page, '/admin/categories', 'Categories', change);
}

// A fetched body's original size and compression do not describe the
// replacement. Let Playwright calculate Content-Length from the new bytes.
export function fulfillModified(route, response, payload) {
  const headers = response.headers();
  delete headers['content-length'];
  delete headers['content-encoding'];
  return route.fulfill({ status: response.status(), headers, ...payload });
}

export async function visitListWith(page, path, heading, change) {
  const link = page.locator(`#flint-sidebar nav a[href="${path}"]`);
  await visitWithResponse(page, { path, link, heading, status: 200 }, async route => {
    const response = await route.fetch();
    const data = await response.json();
    change(data.props);
    await fulfillModified(route, response, { json: data });
  });
}

// Keep interception active until Inertia renders the destination. Removing
// the last route mid-visit can stall a lazy-loaded module in Chromium.
export async function visitWithResponse(page, { path, link, heading, status }, respond) {
  const pattern = '**' + path;
  let visits = 0;
  const fixture = route => {
    visits++;
    return respond(route);
  };
  await page.route(pattern, fixture);
  try {
    const [response] = await Promise.all([
      page.waitForResponse(res => new URL(res.url()).pathname === path &&
        res.request().method() === 'GET' && res.request().headers()['x-inertia'] === 'true'),
      link.click(),
    ]);
    expect(response.status()).toBe(status);
    expect(Number(response.headers()['content-length'])).toBe((await response.body()).byteLength);
    await expect(page).toHaveURL(path);
    await expect(page.getByRole('heading', { name: heading, exact: true })).toBeVisible();
    expect(visits).toBe(1);
  } finally {
    await page.unroute(pattern, fixture);
  }
}

// In the compatibility matrix a fallback to embedded assets must fail the case.
export async function checkStockClient(page, client) {
  const directory = process.env.FLINT_TEST_STOCK_DIST;
  if (!directory) return;
  const manifest = JSON.parse(await readFile(join(directory, 'flint-manifest.json'), 'utf8'));
  expect(manifest.client).toBe(client);
  const entry = await page.locator('script[type="module"][src*="/app.js"]').getAttribute('src');
  const asset = await page.request.get(entry);
  expect(asset.ok()).toBe(true);
  expect(createHash('sha256').update(await asset.body()).digest('hex')).toBe(manifest.assetHashes['app.js']);
}

// Live validation and saving share the same HTTP method and route.
export function isFormSubmission(request, method) {
  return request.method() === method && request.headers().precognition !== 'true';
}

// Generate a single-sheet workbook independently of Flint, with a deliberate gap
// before the invalid row and a text identifier whose leading zeroes must survive.
export function importWorkbook(seller = 'Missing seller') {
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

// Inspect actual downloads with an independent reader. The order sheet uses
// inline text cells for identifiers and codes, and numeric cells for totals.
export function readRows(path, format) {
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

export async function signInDirectory(page, email = 'directory-owner@example.test') {
  await page.goto('/panel/login?lang=en');
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill('directory-fixture-password');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/panel$/);
}

export async function signIn(page, email = 'admin@example.test') {
  await page.goto('/login');
  await page.getByLabel('Email').fill(email);
  await page.getByLabel('Password').fill('local-flint-demo');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page.getByRole('heading', { name: hostHeading })).toBeVisible();
}

export function field(page, name) {
  // The table header and its visibility switch can share the field's label.
  return page.getByLabel(name, { exact: true }).and(page.locator('input:visible, select:visible, textarea:visible'));
}

const button = (scope, name) => scope.getByRole('button', { name, exact: true });

export async function grantOrderReports(page, permissions = [], role = { id: 'reports', name: 'Order reports' }) {
  await page.goto('/panel/access');
  await button(page, 'Create role').click();
  await page.getByLabel('Role ID').fill(role.id);
  await page.getByLabel('Role name').fill(role.name);
  for (const suffix of ['demo-orders.list', 'demo-orders.export', 'demo-sellers.list', 'demo-products.list']) {
    await page.getByRole('checkbox', { name: 'resource.' + suffix }).check();
  }
  for (const name of permissions) await page.getByRole('checkbox', { name, exact: true }).check();
  await button(page, 'Save').click();
  await expect(page.getByRole('region', { name: 'Roles', exact: true })
    .getByRole('listitem').filter({ hasText: role.name })).toBeVisible();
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
  await assignments.getByLabel('Role', { exact: true }).selectOption(role.id);
  await assignments.getByLabel('Scope', { exact: true }).selectOption('panel');
  await button(assignments, 'Assign role').click();
  await expect(assignments.getByText(role.name + ' · Entire panel', { exact: true })).toBeVisible();
}

export async function previewOrderReports(page) {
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
  return preview;
}
