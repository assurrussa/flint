import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

const keys = '/panel/settings/mcp-keys';
const clients = '/panel/settings/mcp-clients';
const remote = process.env.FLINT_TEST_MCP_REMOTE_PROPOSALS === '1';
const proposals = '/panel/mcp/proposals';
const products = '/panel/demo-products';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });

async function openProposal(page, record) {
  await page.goto(remote ? clients : keys);
  if (remote) {
    await expect(page.getByRole('link', { name: 'MCP keys', exact: true })).toHaveCount(0);
  }
  await page.getByRole('link', { name: 'MCP proposals', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(proposals + '$'));
  if (remote) {
    const back = page.locator('.flint-proposal-heading').getByRole('link', { name: 'MCP clients', exact: true });
    await expect(back).toHaveAttribute('href', clients);
  }
  const item = page.locator('li[data-proposal-id]').filter({ hasText: record });
  const source = remote ? 'Inventory assistant (inventory)' : 'Catalogue review';
  await expect(item).toContainText(source);
  const link = item.getByRole('link', { name: 'View', exact: true });
  const path = await link.getAttribute('href');
  expect(path).toMatch(/^\/panel\/mcp\/proposals\/p_[a-z0-9]+$/);
  await link.click();
  await expect(button(page, 'Apply')).toBeEnabled();
  await expect(button(page, 'Reject')).toBeEnabled();
  await expect(page.locator('article.flint-proposal')).toContainText(source);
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

async function grantPriceUpdates(page) {
  const path = remote ? clients : keys;
  const action = remote ? 'Grant access' : 'Create key';
  await page.goto(path);
  await button(page, action).click();
  const form = page.getByRole('form', { name: action });
  if (!remote) await form.getByLabel('Key name').fill('Stock assistant');
  await form.getByLabel('Current password').fill('directory-fixture-password');
  const products = form.getByRole('checkbox', { name: 'demo-products', exact: true });
  const sellers = form.getByRole('checkbox', { name: 'demo-sellers', exact: true });
  const create = form.getByRole('checkbox', { name: /^Allow creation proposals/ });
  const update = form.getByRole('checkbox', { name: /^Allow update proposals/ });
  await products.check();
  await expect(form.locator('.flint-mcp-resources > p[aria-live]')).toContainText('Read access · 1 of');
  await expect(create).toBeDisabled();
  await expect(create).toHaveAccessibleDescription('Select demo-sellers to allow creation proposals.');
  await expect(update).not.toBeChecked();
  await sellers.check();
  await expect(create).not.toBeChecked();
  await create.check();
  const name = form.getByRole('combobox', { name: 'Create with name', exact: true });
  await expect(name).toHaveValue('review');
  await expect(name.locator('option[value="none"]')).toHaveCount(0);
  await expect(name.locator('option[value="direct"]')).toHaveCount(0);
  await sellers.uncheck();
  await expect(name).toHaveCount(0);
  await expect(create).not.toBeChecked();
  await update.check();
  const issued = page.waitForResponse(r => r.request().method() === 'POST' && r.url().endsWith(path));
  await button(form, action).click();
  expect((await issued).status()).toBe(200);
  if (remote) await expect(form).toHaveCount(0);
  else await button(page, 'Close').click();
  await page.reload();
  const row = page.locator('.flint-mcp-list li').filter({ hasText: remote ? 'Inventory assistant' : 'Stock assistant' }).first();
  await expect(row).toContainText('Update proposals');
  await expect(row).not.toContainText('Creation proposals');
  await expect(row).not.toContainText('demo-sellers');
}

if (!remote) {
  test('personal keys opt into create and update separately and require seller reads', async ({ page }) => {
    await signInDirectory(page);
    await grantPriceUpdates(page);
  });
}

test('mobile create recovers a committed decision after losing the response', async ({ page }) => {
  await signInDirectory(page);
  expect(await product(page, 'Studio lamp')).toHaveLength(0);
  await page.setViewportSize({ width: 390, height: 844 });
  const path = await openProposal(page, 'Create record');
  await expect(page.getByRole('table', { name: /Proposal fields/ }).locator('td span').first()).toBeVisible();
  await expect(page.getByText('Applying saves all proposed changes together.')).toBeVisible();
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
  await page.setViewportSize({ width: 320, height: 680 });
  const diff = page.getByRole('table', { name: /Proposal fields/ });
  await expect(diff.locator('td span').filter({ hasText: 'Before' }).first()).toBeVisible();
  await expect(diff.locator('td span').filter({ hasText: 'Proposed value' }).first()).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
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

// Revoke the fixture grant only after testing all its pending proposals.
if (remote) {
  test('revocation blocks an open review and a new grant cannot revive it', async ({ page, context }) => {
    await signInDirectory(page);
    const [sample] = await product(page, 'Revocation sample');
    const path = await openProposal(page, 'demo-products #' + sample.id);
    const settings = await context.newPage();
    await settings.goto(clients);
    const issued = settings.locator('.flint-mcp-list li').first();
    await expect(issued).toContainText('Creation proposals');
    await expect(issued).toContainText('Update proposals');
    await button(issued, 'Revoke').click();
    await button(settings.getByRole('dialog', { name: 'Revoke access' }), 'Revoke').click();
    await expect(issued).toContainText('Access revoked');
    await expect(issued).not.toContainText('Creation proposals');
    await expect(issued).not.toContainText('Update proposals');
    const decision = page.waitForResponse(r => r.request().method() === 'POST' && r.url().endsWith(path + '/apply'));
    await button(page, 'Apply').click();
    expect([403, 404]).toContain((await decision).status());
    await expect(page.locator('article.flint-proposal')).toHaveCount(0);
    await expect(page.getByRole('alert')).toBeVisible();
    await grantPriceUpdates(settings);
    await settings.close();
    expect([403, 404]).toContain((await page.request.get(path)).status());
    const [unchanged] = await product(page, 'Revocation sample');
    expect(unchanged.values.price).toBe(sample.values.price);
    expect(unchanged.revision).toBe(sample.revision);
  });
}
