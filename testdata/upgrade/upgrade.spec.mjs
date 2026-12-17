import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { field, signInDirectory } from './support.js';

const install = process.env.UPGRADE_STAGE === 'install';
const products = '/panel/demo-products';
const original = 'UPGRADE LAMP';
const photo = readFileSync(new URL('./signal-lamp.png', import.meta.url));
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const title = page => field(page, 'Product');
const product = (page, name) => page.getByRole('row').filter({ has: page.getByRole('cell', { name, exact: true }) });

async function headers(page) {
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  return { Accept: 'application/json', 'X-CSRF-TOKEN': token };
}

async function create(page, name) {
  const response = await page.request.post(products, {
    headers: await headers(page), data: { values: { name, seller: '1', price: '12010' } },
  });
  expect(response.status()).toBe(200);
  await page.goto(products);
  await expect(product(page, name)).toBeVisible();
}

async function assignGuideRole(page) {
  await page.goto('/panel/access');
  await button(page, 'Create role').click();
  await page.getByLabel('Role ID').fill('shop-guide');
  await page.getByLabel('Role name').fill('Guide reader');
  await page.getByRole('checkbox', { name: /appearance\.update$/ }).check();
  await button(page, 'Save').click();
  await expect(page.getByText('Guide reader').first()).toBeVisible();
  await page.getByRole('tab', { name: 'Members' }).click();
  await page.getByLabel('Member namespace', { exact: true }).fill('flint-admin');
  await page.getByLabel('Member subject', { exact: true }).fill('2');
  await button(page, 'Add member').click();
  await expect(page.getByRole('region', { name: 'Members', exact: true }).getByText('flint-admin/2', { exact: true })).toBeVisible();
  await page.getByRole('tab', { name: 'Assignments' }).click();
  await page.getByLabel('Member', { exact: true }).selectOption({ label: 'flint-admin/2' });
  await page.getByLabel('Role', { exact: true }).selectOption('shop-guide');
  await page.getByLabel('Scope', { exact: true }).selectOption('panel');
  await button(page, 'Assign role').click();
  await expect(page.getByRole('region', { name: 'Assigned roles' })).toContainText('Guide reader');
}

async function checkCustomField(page) {
  const categories = '/panel/shop-categories';
  await page.goto(categories);
  await expect(product(page, 'Other team')).toHaveCount(0);
  await expect(product(page, 'Restricted')).toHaveCount(0);
  const current = install ? 'Office' : 'OFFICE SUPPLIES';
  await product(page, current).getByRole('link', { name: 'Edit', exact: true }).click();
  const code = page.locator('[data-catalog-code]');
  await expect(code).toHaveValue(current);
  const updated = install ? 'Office supplies' : 'Office goods';
  await code.fill(updated);
  await expect(code).toHaveValue(updated.toUpperCase());
  await button(page, 'Save').click();
  await expect(page).toHaveURL(/\/panel\/shop-categories$/);
  await page.reload();
  await expect(product(page, updated.toUpperCase())).toBeVisible();
}

async function checkQueue(page) {
  if (install) {
    await page.goto('/panel/demo-orders?filter.fulfillment=pickup');
    await button(page, 'Export').click();
    const queued = page.waitForResponse(response => response.request().method() === 'POST'
      && new URL(response.url()).pathname === '/panel/demo-orders/export/queue');
    await button(page.getByRole('form', { name: 'Export' }), 'Queue CSV').click();
    expect((await queued).status()).toBe(202);
  }
  await page.goto('/panel/operations');
  await expect(page.locator('li[data-operation-id]')).toHaveAttribute('data-status', 'queued');
}

async function installProduct(page) {
  await create(page, 'BEFORE PHOTO');
  await button(page, 'Customize view').click();
  const saved = page.waitForResponse(res => res.url().endsWith('/settings/workspace')
    && res.request().method() === 'POST' && res.request().postDataJSON().key === 'grid:demo-products');
  await page.getByRole('dialog', { name: 'Customize view' })
    .getByRole('combobox', { name: 'Density' }).selectOption('spacious');
  expect((await saved).status()).toBe(200);
  await button(page, 'Done').click();

  await product(page, 'BEFORE PHOTO').getByRole('link', { name: 'Edit', exact: true }).click();
  await title(page).fill(original);
  await expect(title(page)).toHaveValue(original);
  await field(page, 'Price').fill('12020');
  await page.getByLabel('Product photo', { exact: true }).setInputFiles({
    name: 'lamp.png', mimeType: 'image/png', buffer: photo,
  });
  await button(page, 'Save').click();
  await expect(page).toHaveURL(/\/panel\/demo-products$/);
}

async function checkProduct(page) {
  await page.goto(products);
  await expect(page.locator('.datagrid-scroll')).toHaveAttribute('data-density', 'spacious');
  const row = product(page, original);
  await button(row, 'View').click();
  const detail = page.locator('.flint-record-detail[open]');
  await detail.getByRole('tab', { name: 'History' }).click();
  await expect(detail.getByText('Record created', { exact: true })).toBeVisible();
  await button(detail, 'Compare').click();
  const comparison = detail.getByRole('region', { name: 'Version comparison' });
  await expect(comparison.locator('del')).toContainText(['120.10']);
  await expect(comparison.locator('ins')).toContainText(['120.20']);
  await page.goto(products);
  const edit = product(page, original).getByRole('link', { name: 'Edit', exact: true });
  const href = await edit.getAttribute('href');
  await edit.click();
  await expect(title(page)).toHaveValue(original);
  await expect(field(page, 'Price')).toHaveValue('12020');
  const image = page.getByRole('img', { name: 'Product photo', exact: true });
  await expect(image).toBeVisible();
  const url = await image.getAttribute('src');
  const download = await page.request.get(url);
  expect(download.status()).toBe(200);
  expect((await download.body()).equals(photo)).toBe(true);
  return { href, url };
}

async function checkMember(browser, baseURL, { href, url }) {
  const member = await browser.newPage({ baseURL });
  try {
    await signInDirectory(member, 'directory-member@example.test');
    await member.goto('/panel/guide');
    await expect(member.getByText('Names use uppercase.')).toBeVisible();
    await expect(member.locator('html')).toHaveAttribute('data-shop', 'existing');
    expect((await member.request.get('/panel/access/administrators')).status()).toBe(403);
    expect((await member.request.get(href)).status()).toBe(404);
    expect((await member.request.get(url)).status()).toBe(403);
    const write = await member.request.post(products, {
      headers: await headers(member), data: { values: { name: 'BLOCKED', seller: '1', price: '1' } },
    });
    expect(write.status()).toBe(403);
  } finally {
    await member.close();
  }
}

async function saveName(page, status) {
  const response = page.waitForResponse(res => res.url().endsWith('/sections/name') && res.request().method() === 'PATCH');
  await page.locator('[data-section-key="name"]').getByRole('button', { name: /^Save / }).click();
  expect((await response).status()).toBe(status);
}

async function conflict(page, href) {
  const other = await page.context().newPage();
  await other.goto(href);
  await title(other).fill('NEW VALUE');
  await title(page).fill('MY DRAFT');
  await field(page, 'Price').fill('19000');
  await saveName(other, 200);
  await saveName(page, 409);
  const comparison = page.locator('[data-section-key="name"]').getByRole('alert');
  await expect(comparison).toContainText('NEW VALUE');
  await expect(comparison).toContainText('MY DRAFT');
  await button(comparison, 'Use current values').click();
  await expect(title(page)).toHaveValue('NEW VALUE');
  await expect(field(page, 'Price')).toHaveValue('19000');
  await other.reload();
  await expect(title(other)).toHaveValue('NEW VALUE');
  await expect(field(other, 'Price')).toHaveValue('12020');
  await create(other, 'AFTER UPGRADE');
}

test(process.env.UPGRADE_STAGE + ' an existing shop', async ({ page, browser, baseURL }) => {
  await signInDirectory(page);
  if (install) {
    await assignGuideRole(page);
    await installProduct(page);
  }
  await checkQueue(page);
  await checkCustomField(page);
  const links = await checkProduct(page);
  await checkMember(browser, baseURL, links);
  if (!install) await conflict(page, links.href);
});
