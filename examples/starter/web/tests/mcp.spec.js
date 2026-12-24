import { openSettingsSections } from './settings-navigation.js';
import { expect, test } from '@playwright/test';
import { fulfillModified, signInDirectory } from './support.js';

const keysPath = '/panel/settings/mcp-keys';
const button = (scope, name) => scope.getByRole('button', { name, exact: true });
const settings = page => page.getByRole('navigation', { name: 'Settings', exact: true });
const row = (page, name) => page.locator('.flint-mcp-list li').filter({ has: page.getByRole('heading', { name, exact: true }) });
const secret = page => page.locator('.flint-mcp-token');

async function openForm(page, name) {
  await button(page, 'Create key').click();
  const form = page.getByRole('form', { name: 'Create key' });
  await form.getByLabel('Key name').fill(name);
  await form.getByLabel('Current password').fill('directory-fixture-password');
  return form;
}

async function issue(page, form, resource) {
  await form.getByRole('checkbox', { name: resource, exact: true }).check();
  const days = form.getByRole('spinbutton', { name: 'Access duration in days' });
  await expect(days).toHaveValue('30');
  await button(form, '7').click();
  await expect(days).toHaveValue('7');
  await days.fill('46');
  await expect(form).toContainText('Expires');
  const pending = page.waitForResponse(r => r.request().method() === 'POST' && new URL(r.url()).pathname === keysPath);
  await button(form, 'Create key').click();
  const response = await pending;
  expect(response.ok()).toBe(true);
  const issued = (await response.json()).key;
  expect(Date.parse(issued.expiresAt) - Date.parse(issued.createdAt)).toBe(46 * 86400000);
  expect(response.headers()['cache-control']).toContain('no-store');
  expect(response.headers()['x-inertia']).toBeUndefined();
  await expect(secret(page)).toBeVisible();
  // Keep the value out of browser traces, assertion output and clipboard.
  expect(await page.evaluate(() => {
    const token = document.querySelector('.flint-mcp-token').textContent;
    return /^flint_mcp_[a-f0-9]{32}\.[\w-]{43}$/.test(token) &&
      !JSON.stringify([history.state, localStorage, sessionStorage, location.href]).includes(token);
  })).toBe(true);
}

test('personal MCP keys are shown once, scoped at issue and revoked individually', async ({ page }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, 'clipboard', { value: {
      async writeText(value) {
        window.copiedMCPKey = value === document.querySelector('.flint-mcp-token').textContent;
      },
    } });
  });
  await signInDirectory(page);
  await page.goto('/panel/settings/interface');
  const link = settings(page).getByRole('link', { name: 'MCP keys', exact: true });
  await expect(link).toHaveAttribute('href', keysPath);
  await link.click();
  await expect(link).toHaveAttribute('aria-current', 'page');
  const missingCSRF = await page.request.post(keysPath, { data: {} });
  expect(missingCSRF.status()).toBe(419);
  const first = await openForm(page, 'Inventory');
  await expect(first.getByRole('checkbox')).toHaveCount(2);
  await expect(first).toContainText('id, name, price');
  await expect(first).toContainText('id, status, fulfillment, total');
  await expect(first).not.toContainText('address');
  await button(first, 'Create key').click();
  await expect(page.getByRole('alert')).toContainText('Select at least one resource.');
  await issue(page, first, 'demo-products');
  await page.locator('.flint-locale summary').click();
  await button(page, 'Русский').click();
  await expect(button(page, 'Скопировать ключ')).toBeVisible();
  await expect(secret(page)).toBeVisible();
  await page.locator('.flint-locale summary').click();
  await button(page, 'English').click();
  await expect(secret(page)).toBeVisible();
  await button(page, 'Copy key').click();
  await expect(page.getByText('Key copied.', { exact: true })).toBeVisible();
  expect(await page.evaluate(() => window.copiedMCPKey)).toBe(true);
  await button(page, 'Close').click();
  await expect(secret(page)).toHaveCount(0);
  const inventory = row(page, 'Inventory');
  await expect(inventory).toContainText('demo-products');
  await expect(inventory).not.toContainText('demo-orders');
  await page.setViewportSize({ width: 390, height: 844 });
  await issue(page, await openForm(page, 'Orders'), 'demo-orders');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  const interfaceLink = settings(page).getByRole('link', { name: 'Interface', exact: true });
  await openSettingsSections(page);
  await interfaceLink.click();
  // Session history revalidates the document after the address bar changes.
  // Wait for the destination screen before traversing again.
  await expect(page).toHaveURL(/\/panel\/settings\/interface$/);
  await expect(settings(page).locator('a[aria-current=page]')).toHaveText('Interface');
  await page.goBack();
  await expect(page).toHaveURL(/\/panel\/settings\/mcp-keys$/);
  await expect(inventory).toBeVisible();
  await expect(secret(page)).toHaveCount(0);
  await page.goForward();
  await expect(page).toHaveURL(/\/panel\/settings\/interface$/);
  await expect(settings(page).locator('a[aria-current=page]')).toHaveText('Interface');
  await page.goBack();
  await expect(page).toHaveURL(/\/panel\/settings\/mcp-keys$/);
  await expect(inventory).toBeVisible();
  await expect(secret(page)).toHaveCount(0);
  await page.reload();
  await expect(secret(page)).toHaveCount(0);
  expect(await page.evaluate(() => !document.documentElement.innerHTML.includes('flint_mcp_'))).toBe(true);
  await button(inventory, 'Revoke').click();
  const dialog = page.getByRole('dialog', { name: 'Revoke key' });
  await button(dialog, 'Cancel').click();
  await button(inventory, 'Revoke').click();
  await button(dialog, 'Revoke').click();
  await expect(inventory).toContainText('Key revoked');
  await page.reload();
  await expect(inventory).toContainText('Key revoked');
  await expect(button(inventory, 'Revoke')).toHaveCount(0);
  await expect(button(row(page, 'Orders'), 'Revoke')).toBeEnabled();
});

test('a key can still be revoked when access is suspended or cannot be verified', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(keysPath);
  const name = 'Access check';
  await issue(page, await openForm(page, name), 'demo-products');
  await button(page, 'Close').click();
  const key = row(page, name);
  for (const [status, label] of [['suspended', 'Access suspended'], ['unavailable', 'Could not verify access']]) {
    await settings(page).getByRole('link', { name: 'Interface', exact: true }).click();
    await expect(page).toHaveURL(/\/panel\/settings\/interface$/);
    // The Go suite covers the policy change. Substitute only the resulting
    // screen state here and keep the issued key and revocation route real.
    await page.route('**' + keysPath, async route => {
      const response = await route.fetch();
      const data = await response.json();
      const screen = data.props.mcpKeys;
      screen.canIssue = false;
      screen.resources = [];
      screen.keys.find(item => item.name === name).status = status;
      await fulfillModified(route, response, { json: data });
    }, { times: 1 });
    await settings(page).getByRole('link', { name: 'MCP keys', exact: true }).click();
    await expect(key.getByText(label, { exact: true })).toHaveAttribute('data-tone', 'warning');
    await expect(button(page, 'Create key')).toHaveCount(0);
    await expect(button(key, 'Revoke')).toBeEnabled();
  }
  await button(key, 'Revoke').click();
  await button(page.getByRole('dialog', { name: 'Revoke key' }), 'Revoke').click();
  await expect(key).toContainText('Key revoked');
  await expect(button(key, 'Revoke')).toHaveCount(0);
});

test('leaving the key screen dismisses a late response', async ({ page }) => {
  await signInDirectory(page);
  await page.goto(keysPath);
  const form = await openForm(page, 'Late response');
  await form.getByRole('checkbox', { name: 'demo-orders' }).check();
  // A response can arrive despite cancellation if the network already finished.
  await page.evaluate(path => {
    const fetch = window.fetch;
    window.fetch = (url, options) => {
      if (options?.method !== 'POST' || url !== path) return fetch(url, options);
      window.mcpSignal = options.signal;
      return new Promise(resolve => {
        window.finishIssue = () => resolve(Response.json({ token: 'late-test-result', key: {
          id: 'late', name: 'Late response', resources: ['demo-orders'], status: 'active',
          createdAt: '2026-12-13T10:00:00Z', expiresAt: '2027-01-12T10:00:00Z',
        } }));
      });
    };
  }, keysPath);
  await button(form, 'Create key').click();
  expect(await page.evaluate(async () => {
    window.dispatchEvent(new PageTransitionEvent('pagehide'));
    window.finishIssue();
    await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)));
    return window.mcpSignal.aborted;
  })).toBe(true);
  await expect(form).toHaveCount(0);
  await expect(secret(page)).toHaveCount(0);
  await expect(button(page, 'Create key')).toBeEnabled();
  await expect(row(page, 'Late response')).toHaveCount(0);
});
