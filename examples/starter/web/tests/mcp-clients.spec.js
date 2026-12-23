import { expect, test } from '@playwright/test';
import { fulfillModified, signInDirectory } from './support.js';

const clientsPath = '/panel/settings/mcp-clients';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const settings = page => page.getByRole('navigation', { name: 'Settings', exact: true });
const rows = page => page.locator('.flint-mcp-list li');
const password = 'directory-fixture-password';
const privateData = /directory-fixture-password|oauth-subject-fixture|introspection-fixture/;

async function capture(page, info, name) {
  const path = info.outputPath(name + '.png');
  await page.mouse.move(1, 1);
  await page.screenshot({ path, animations: 'disabled', fullPage: true });
  await info.attach(name, { path, contentType: 'image/png' });
}

async function openForm(page) {
  await button(page, 'Grant access').click();
  const form = page.getByRole('form', { name: 'Grant access' });
  await expect(form.getByRole('combobox', { name: 'MCP client' })).toHaveValue('inventory');
  await expect(form.getByRole('checkbox')).toHaveCount(1);
  await expect(form).toContainText('id, name, price');
  await expect(form).not.toContainText(/demo-orders|demo-sellers|proposal/i);
  await expect(form.getByLabel('Current password')).toHaveValue('');
  return form;
}

async function grant(page, form) {
  const days = form.getByRole('spinbutton', { name: 'Access duration in days' });
  await expect(days).toHaveValue('30');
  await button(form, '7').click();
  await expect(days).toHaveValue('7');
  await days.fill('46');
  await expect(form).toContainText('Expires');
  await form.getByRole('checkbox', { name: 'demo-products' }).check();
  await form.getByLabel('Current password').fill(password);
  const pending = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === clientsPath);
  await button(form, 'Grant access').click();
  const response = await pending;
  expect(response.ok()).toBe(true);
  const issued = (await response.json()).grant;
  expect(Date.parse(issued.expiresAt) - Date.parse(issued.createdAt)).toBe(46 * 86400000);
  expect(response.headers()['cache-control']).toContain('no-store');
  expect(response.headers()['x-inertia']).toBeUndefined();
  const result = await response.json();
  expect(privateData.test(JSON.stringify(result))).toBe(false);
  expect(result).not.toHaveProperty('token');
  expect(result.grant).toMatchObject({ clientId: 'inventory', resources: ['demo-products'] });
  await expect(form).toHaveCount(0);
  await expect(rows(page).first()).toContainText('Inventory assistant');
  await expect(rows(page).first()).toContainText('Access granted');
  await expect(rows(page).first()).toContainText('Never used');
  return result;
}

test('remote clients receive explicit, replaceable read access under the panel prefix', async ({ page }, info) => {
  await signInDirectory(page);
  await page.goto('/panel/settings/interface');
  await expect(settings(page).getByRole('link', { name: 'MCP keys' })).toHaveCount(0);
  const link = settings(page).getByRole('link', { name: 'MCP clients', exact: true });
  await expect(link).toHaveAttribute('href', clientsPath);
  const opening = page.waitForResponse(r => r.request().method() === 'GET' && new URL(r.url()).pathname === clientsPath);
  await link.click();
  // Inspect the actual props before Inertia encrypts the history entry.
  const response = await opening;
  expect(response.headers()['x-inertia']).toBe('true');
  const envelope = await response.json();
  expect(envelope.encryptHistory).toBe(true);
  expect(privateData.test(JSON.stringify(envelope))).toBe(false);
  expect(envelope.props.mcpClients.clients[0].revision).toMatch(/.+/);
  await expect(link).toHaveAttribute('aria-current', 'page');
  await expect(page.getByText('https://panel.example.test/mcp')).toBeVisible();
  expect((await page.request.post(clientsPath, { data: {} })).status()).toBe(419);
  const form = await openForm(page);
  await form.getByLabel('Current password').fill(password);
  await button(form, 'Grant access').click();
  await expect(page.getByRole('alert')).toContainText('Select at least one resource.');
  const first = await grant(page, form);
  await expect(page.getByText('Access granted. Sign in from your MCP client.')).toBeVisible();
  await page.reload();
  await expect(rows(page).first()).toContainText('demo-products');
  await capture(page, info, 'mcp-clients');

  await page.setViewportSize({ width: 390, height: 844 });
  const again = await openForm(page);
  await expect(again.getByRole('checkbox')).not.toBeChecked();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await capture(page, info, 'mcp-clients-mobile');
  const second = await grant(page, again);
  expect(second.replacedId).toBe(first.grant.id);
  expect(second.grant.id).not.toBe(first.grant.id);
  await expect(rows(page).nth(1)).toContainText('Access revoked');
  await expect(button(rows(page).nth(1), 'Revoke')).toHaveCount(0);
  await expect(button(page, 'Revoke')).toHaveCount(1);
  expect(await page.evaluate(pattern => new RegExp(pattern).test(
    JSON.stringify([history.state, localStorage, sessionStorage, document.documentElement.innerHTML])
  ), privateData.source)).toBe(false);

  await button(page, 'Revoke').click();
  const dialog = page.getByRole('dialog', { name: 'Revoke access' });
  await expect(dialog).toContainText('on all devices');
  await button(dialog, 'Cancel').click();
  await button(page, 'Revoke').click();
  await button(dialog, 'Revoke').click();
  await expect(rows(page).first()).toContainText('Access revoked');
  await page.setViewportSize({ width: 1280, height: 800 });
  const draft = await openForm(page);
  await draft.getByLabel('Current password').fill(password);
  await settings(page).getByRole('link', { name: 'Interface', exact: true }).click();
  await expect(page).toHaveURL(/\/panel\/settings\/interface$/);
  for (let visit = 0; visit < 2; visit++) {
    if (visit) {
      await page.goForward();
      await expect(page).toHaveURL(/\/panel\/settings\/interface$/);
    }
    await page.goBack();
    await expect(page).toHaveURL(/\/panel\/settings\/mcp-clients$/);
    await expect(rows(page).first()).toContainText('Access revoked');
    await expect(button(page, 'Revoke')).toHaveCount(0);
    await expect(draft).toHaveCount(0);
  }
  await page.reload();
  await expect(rows(page).first()).toContainText('Access revoked');
  await expect(button(page, 'Revoke')).toHaveCount(0);
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  await expect(page.getByRole('heading', { name: 'Клиенты MCP' })).toBeVisible();
  await expect(rows(page).first()).toContainText('Доступ отозван');
  await page.locator('.flint-locale summary').click();
  await button(page, 'English').click();
  await expect(page.getByRole('heading', { name: 'MCP clients' })).toBeVisible();
});

test('a client can still be revoked after losing the right to grant access', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(clientsPath);
  const { grant: issued } = await grant(page, await openForm(page));
  await settings(page).getByRole('link', { name: 'Interface', exact: true }).click();
  await expect(page).toHaveURL(/\/panel\/settings\/interface$/);
  // Preserve the real revocation route. The Go suite exercises policy changes.
  await page.route('**' + clientsPath, async route => {
    const response = await route.fetch();
    const data = await response.json();
    const screen = data.props.mcpClients;
    screen.canIssue = false;
    screen.clients = [];
    screen.grants.find(item => item.id === issued.id).status = 'suspended';
    await fulfillModified(route, response, { json: data });
  }, { times: 1 });
  await settings(page).getByRole('link', { name: 'MCP clients', exact: true }).click();
  await expect(rows(page).filter({ hasText: 'Access suspended' })).toHaveCount(1);
  await expect(button(page, 'Grant access')).toHaveCount(0);
  await button(page, 'Revoke').click();
  await button(page.getByRole('dialog', { name: 'Revoke access' }), 'Revoke').click();
  await expect(rows(page).filter({ hasText: 'Access suspended' })).toHaveCount(0);
  await expect(page.getByText('Access revoked on all devices.')).toBeVisible();
});

test('switching languages relabels the second factor without discarding the selection', async ({ page }) => {
  await signInDirectory(page);
  await page.goto('/panel/settings/interface');
  // The browser employee has no second factor. Override only the two label props.
  await page.route('**' + clientsPath, async route => {
    const response = await route.fetch();
    const data = await response.json();
    const screen = data.props.mcpClients;
    screen.codeLabel = 'Recovery code';
    screen.codeLabels = { en: 'Recovery code', ru: 'Резервный код' };
    await fulfillModified(route, response, { json: data });
  }, { times: 1 });
  await settings(page).getByRole('link', { name: 'MCP clients', exact: true }).click();
  const form = await openForm(page);
  await form.getByRole('checkbox').check();
  await expect(form.getByLabel('Recovery code')).toBeVisible();
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  await expect(page.getByLabel('Резервный код')).toBeVisible();
  await expect(page.getByRole('checkbox', { name: 'demo-products' })).toBeChecked();
  await page.locator('.flint-locale summary').click();
  await button(page, 'English').click();
  await expect(form.getByLabel('Recovery code')).toBeVisible();
  await expect(form.getByRole('checkbox')).toBeChecked();
});
