import { copyFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { grantOrderReports, signInDirectory } from './support.js';

const path = '/panel/developer/fields';
const products = path + '/demo-products';
const orders = path + '/demo-orders';
const data = async page => JSON.parse(await page.locator('script[data-page]').first().textContent());

test('a developer can inspect bindings across resources without storing schema or row values', async ({ page }, info) => {
  await signInDirectory(page);
  await page.goto('/panel/demo-products');
  await expect(page.getByRole('link', { name: 'Model fields', exact: true }).first()).toBeVisible();
  expect(JSON.stringify(await data(page))).not.toContain('flintModelFields');
  await page.getByRole('link', { name: 'Model fields', exact: true }).first().click();
  await expect(page.getByRole('heading', { name: 'Model fields', exact: true })).toBeVisible();
  const picker = page.getByRole('combobox', { name: 'Resource', exact: true });
  await picker.selectOption({ label: 'demo-products' });
  await expect(page).toHaveURL(new RegExp(products + '$'));
  const table = page.getByRole('table', { name: 'Field map' });
  await expect(table).toContainText('SellerID');
  await expect(table).toContainText('seller_id');
  await expect(table).toContainText('belongs_to');
  await expect(table).toContainText('Column found');
  await expect(table).not.toContainText('Column missing');
  await expect(table).not.toContainText('Cannot verify');
  await page.reload();
  const initial = await data(page);
  const snapshot = initial.flash.flintModelFields;
  expect(snapshot.report.ok).toBe(true);
  expect(snapshot.report.resource).toBe('demo-products');
  expect(snapshot.report.fields.some(f => f.goField === 'SellerID' && f.column === 'seller_id')).toBeTruthy();
  expect(JSON.stringify(snapshot)).not.toMatch(/Northwind Works|directory-owner@|csrf|DATABASE_URL|sqlite:/i);
  expect(JSON.stringify(initial.props)).not.toMatch(/flintModelFields|SellerID|goField/);
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toMatch(/flintModelFields|SellerID|goField/);
  for (const width of [1280, 375]) {
    await page.emulateMedia({ colorScheme: width === 375 ? 'dark' : 'light' });
    await page.setViewportSize({ width, height: 900 });
    await expect(table).toBeVisible();
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(width);
    if (width === (info.project.name === 'react' ? 1280 : 375)) {
      await page.mouse.move(1, 1);
      await page.evaluate(() => document.fonts.ready);
      const file = info.outputPath('model-fields.png');
      await page.screenshot({ path: file, animations: 'disabled' });
      await info.attach('model-fields', { path: file, contentType: 'image/png' });
      if (process.env.FLINT_TEST_FIELDS_SCREENSHOTS === '1') {
        await copyFile(file, new URL('../../../../docs/model-fields-' + info.project.name + '.png', import.meta.url));
      }
    }
  }
  await picker.selectOption({ label: 'demo-orders' });
  await expect(page).toHaveURL(new RegExp(orders + '$'));
  await expect(table).toContainText('has_many');
  await expect(table).not.toContainText('Northwind Works');
  await expect(table).not.toContainText('Cannot verify');
  // Independent sessions reload on Back to recheck access. The developer
  // still has permission, so the new document may carry a fresh flash.
  const [response] = await Promise.all([
    page.waitForResponse(r => r.request().isNavigationRequest() && new URL(r.url()).pathname === products),
    page.goBack(),
  ]);
  expect(response.status()).toBe(200);
  await expect(page).toHaveURL(new RegExp(products + '$'));
  await expect(table).toContainText('SellerID');
  const restored = await data(page);
  expect(restored.flash.flintModelFields.report.resource).toBe('demo-products');
  expect(JSON.stringify(restored.props)).not.toMatch(/flintModelFields|SellerID|goField/);
  expect(await page.evaluate(() => JSON.stringify(history.state))).not.toMatch(/flintModelFields|SellerID|goField/);
});

test('ordinary list grants cannot disclose bindings via HTML, Inertia or partial visits', async ({ page, browser }) => {
  await signInDirectory(page);
  await grantOrderReports(page);
  const reader = await browser.newPage({ baseURL: new URL(page.url()).origin });
  try {
    await signInDirectory(reader, 'directory-member@example.test');
    await reader.goto('/panel/demo-orders');
    await expect(reader.getByRole('heading', { name: 'Demo orders' })).toBeVisible();
    await expect(reader.getByRole('link', { name: 'Model fields', exact: true })).toHaveCount(0);
    const initial = await data(reader);
    expect(JSON.stringify(initial)).not.toMatch(/flintModelFields|SellerID|goField/);
    const inertia = { 'X-Inertia': 'true', 'X-Inertia-Version': initial.version };
    for (const url of [path, orders, products]) {
      for (const headers of [{}, inertia, { ...inertia, 'X-Inertia-Partial-Component': 'Flint/ModelFields',
        'X-Inertia-Partial-Data': 'fields,flintModelFields,report' }]) {
        const response = await reader.request.get(url, { headers, maxRedirects: 0 });
        expect(response.status()).toBe(403);
        expect(await response.text()).not.toMatch(/flintModelFields|SellerID|goField|field_invoices|Northwind Works/);
      }
    }
  } finally {
    await reader.close();
  }
});

test('Back denies the field map after the owner revokes its grant', async ({ page, browser }) => {
  await signInDirectory(page);
  const role = { id: 'mapper', name: 'Field mapper' };
  const permission = 'View model-fields.view';
  await grantOrderReports(page, [permission], role);
  const reader = await browser.newPage({ baseURL: new URL(page.url()).origin });
  try {
    await signInDirectory(reader, 'directory-member@example.test');
    await reader.goto(products);
    const table = reader.getByRole('table', { name: 'Field map' });
    await expect(table).toContainText('SellerID');
    await reader.goto('/panel/demo-products');
    await page.getByRole('tab', { name: 'Roles', exact: true }).click();
    const edit = page.getByRole('region', { name: 'Roles', exact: true }).getByRole('listitem')
      .filter({ hasText: role.name }).getByRole('button', { name: 'Edit', exact: true });
    await edit.click();
    await page.getByRole('checkbox', { name: permission, exact: true }).uncheck();
    await page.getByRole('button', { name: 'Save', exact: true }).click();
    await expect(edit).toBeEnabled();
    const [response] = await Promise.all([
      reader.waitForResponse(r => r.request().isNavigationRequest() && new URL(r.url()).pathname === products),
      reader.goBack(),
    ]);
    expect(response.status()).toBe(403);
    const privateData = /flintModelFields|SellerID|goField/;
    expect(await response.text()).not.toMatch(privateData);
    await expect(table).toHaveCount(0);
    expect(await reader.content()).not.toMatch(privateData);
    // The ordinary product listing is still accessible in the same session.
    expect((await reader.request.get('/panel/demo-products', { maxRedirects: 0 })).status()).toBe(200);
  } finally {
    await reader.close();
  }
});
