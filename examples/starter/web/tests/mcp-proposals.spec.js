import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const keys = '/panel/settings/mcp-keys';
const proposals = '/panel/mcp/proposals';
const products = '/panel/demo-products';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

async function openProposal(page, record) {
  await page.goto(keys);
  await page.getByRole('link', { name: 'MCP proposals', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(proposals + '$'));
  const item = page.locator('li[data-proposal-id]').filter({ hasText: record });
  await expect(item).toContainText('Catalogue review');
  const link = item.getByRole('link', { name: 'View', exact: true });
  const path = await link.getAttribute('href');
  expect(path).toMatch(/^\/panel\/mcp\/proposals\/p_[a-z0-9]+$/);
  await link.click();
  await expect(button(page, 'Apply')).toBeEnabled();
  await expect(button(page, 'Reject')).toBeEnabled();
  expect(await page.evaluate(() => {
    const serialized = JSON.stringify([history.state, sessionStorage, localStorage, location.href]);
    return !serialized.includes('"proof"') && !serialized.includes('flint_mcp_');
  })).toBe(true);
  return path;
}

async function product(page, name) {
  await page.goto(products + '?filter.search=' + encodeURIComponent(name));
  const { props } = JSON.parse(await page.locator('script[data-page]').first().textContent());
  return props.rows.filter(item => item.values.name === name);
}

async function terminal(page, status) {
  await expect(page.getByText(status, { exact: true })).toBeVisible();
  await expect(button(page, 'Apply')).toHaveCount(0);
  await expect(button(page, 'Reject')).toHaveCount(0);
}

test('personal keys opt into create and update separately and require seller reads', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(keys);
  await button(page, 'Create key').click();
  const form = page.getByRole('form', { name: 'Create key' });
  await form.getByLabel('Key name').fill('Stock assistant');
  await form.getByLabel('Current password').fill('directory-fixture-password');
  const products = form.getByRole('checkbox', { name: 'demo-products', exact: true });
  const sellers = form.getByRole('checkbox', { name: 'demo-sellers', exact: true });
  const create = form.getByRole('checkbox', { name: /^Allow creation proposals/ });
  const update = form.getByRole('checkbox', { name: /^Allow update proposals/ });
  await products.check();
  await expect(create).toBeDisabled();
  await expect(update).not.toBeChecked();
  await sellers.check();
  await expect(create).not.toBeChecked();
  await create.check();
  await sellers.uncheck();
  await expect(create).not.toBeChecked();
  await update.check();
  const issued = page.waitForResponse(r => r.request().method() === 'POST' && r.url().endsWith(keys));
  await button(form, 'Create key').click();
  expect((await issued).status()).toBe(200);
  await button(page, 'Close').click();
  await page.reload();
  const row = page.locator('.flint-mcp-list li').filter({ hasText: 'Stock assistant' });
  await expect(row).toContainText('Update proposals');
  await expect(row).not.toContainText('Creation proposals');
  await expect(row).not.toContainText('demo-sellers');
});

test('mobile create recovers a committed decision after losing the response', async ({ page }) => {
  await signInDirectory(page);
  expect(await product(page, 'Studio lamp')).toHaveLength(0);
  await page.setViewportSize({ width: 390, height: 844 });
  const path = await openProposal(page, 'Create record');
  await expect(page.getByText('Studio lamp', { exact: true }).first()).toBeVisible();
  await expect(page.getByText('Northwind Works (#1)', { exact: true })).toBeVisible();
  await expect(page.getByText(/489\.00/)).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  const denied = await page.request.post(path + '/apply', { data: {} });
  expect(denied.status()).toBe(419);
  let writes = 0;
  await page.route('**' + path + '/apply', async route => {
    writes++;
    const response = await route.fetch();
    expect(response.status()).toBe(200);
    await route.abort('failed');
  });
  await button(page, 'Apply').click();
  await terminal(page, 'Applied');
  expect(writes).toBe(1);
  await page.reload();
  await terminal(page, 'Applied');
  const matches = await product(page, 'Studio lamp');
  expect(matches).toHaveLength(1);
  expect(matches[0].revision).toBe('1');
  expect(String(matches[0].values.price)).toBe('48900');
});

test('price approval wins once across tabs and rejection leaves the product intact', async ({ page, context }) => {
  await signInDirectory(page);
  const [mat] = await product(page, 'Desk Mat');
  const path = await openProposal(page, 'demo-products #' + mat.id);
  await expect(page.getByText('Desk Mat', { exact: true })).toBeVisible();
  await expect(page.getByText(/1,500\.00/)).toBeVisible();
  await expect(page.getByText(/1,299\.00/)).toBeVisible();
  const other = await context.newPage();
  await other.goto(path);
  await expect(button(other, 'Apply')).toBeEnabled();
  await button(page, 'Apply').click();
  await terminal(page, 'Applied');
  await button(other, 'Apply').click();
  await terminal(other, 'Applied');
  await other.close();
  const [updated] = await product(page, 'Desk Mat');
  expect(String(updated.values.price)).toBe('129900');
  expect(Number(updated.revision)).toBe(Number(mat.revision) + 1);
  const [clip] = await product(page, 'Cable Clip');
  await openProposal(page, 'demo-products #' + clip.id);
  await button(page, 'Reject').click();
  await terminal(page, 'Rejected');
  const [unchanged] = await product(page, 'Cable Clip');
  expect(unchanged.values.price).toBe(clip.values.price);
  expect(unchanged.revision).toBe(clip.revision);
});

test('a newer edit invalidates the reviewed price', async ({ page }) => {
  await signInDirectory(page);
  const [lamp] = await product(page, 'Signal Lamp');
  await openProposal(page, 'demo-products #' + lamp.id);
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  const edited = await page.request.patch(products + '/' + lamp.id, {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token },
    data: { values: { price: '240000' }, revision: lamp.revision },
  });
  expect(edited.status()).toBe(200);
  await button(page, 'Apply').click();
  await terminal(page, 'Out of date');
  const [current] = await product(page, 'Signal Lamp');
  expect(String(current.values.price)).toBe('240000');
  expect(Number(current.revision)).toBe(Number(lamp.revision) + 1);
});
