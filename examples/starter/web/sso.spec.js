import { expect, test } from '@playwright/test';
import { existsSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { setTimeout as pause } from 'node:timers/promises';
import { field } from './tests/support.js';

// One panel, issuer and audit trail for the entire rotation sequence.
test.describe.configure({ mode: 'serial' });

const catalog = '/panel/demo-products';
const section = (page, key = 'name') => page.locator(`[data-section-key="${key}"]`);
const save = (page, key) => section(page, key).getByRole('button', { name: /^Save / }).click();
const signal = name => join(process.env.FLINT_TEST_SSO_DIR, name);

function replies(page) {
  const responses = [];
  page.on('response', response => {
    if (response.request().method() === 'PATCH' && response.url().includes('/sections/')) responses.push(response);
  });
  return responses;
}

async function signInOwner(page) {
  await page.getByLabel('Email', { exact: true }).fill('directory-owner@example.test');
  await page.getByLabel('Password', { exact: true }).fill('directory-fixture-password');
  await page.getByRole('button', { name: 'Sign in to your account', exact: true }).click();
}

async function revokeUpdate(browser, baseURL) {
  const owner = await browser.newPage({ baseURL, ignoreHTTPSErrors: true });
  try {
    await owner.goto('/panel/login?lang=en');
    await signInOwner(owner);
    await expect(owner).toHaveURL('/panel');
    const access = '/panel/access';
    const headers = { Accept: 'application/json', 'X-CSRF-TOKEN': await owner.locator('meta[name="csrf-token"]').getAttribute('content') };
    const { snapshot } = await (await owner.request.get(access, { headers })).json();
    const role = snapshot.roles.find(item => item.id === 'catalog-editor');
    expect(role.permissions).toContain('resource.demo-products.update');
    role.permissions = role.permissions.filter(item => item !== 'resource.demo-products.update');
    const changed = await owner.request.post(access, { headers, data: {
      operation: 'put_role', role, expectedGeneration: snapshot.generation,
    } });
    expect(changed.status()).toBe(200);
  } finally {
    await owner.close();
  }
}

test('a real SSO renewal preserves drafts, checks current grants and never replays across logins',
  async ({ page, context, browser, baseURL }) => {
    await page.goto('/panel/login?lang=en&return_to=' + encodeURIComponent(catalog));
    await page.getByRole('button', { name: 'Sign in with AuthHub', exact: true }).click();
    await expect(page).toHaveURL(catalog);
    const product = page.getByRole('row').filter({ hasText: 'Signal Lamp' });
    const link = product.getByRole('link', { name: 'Edit', exact: true });
    const target = await link.getAttribute('href');
    await link.click();
    const other = await context.newPage();
    await other.goto(target);
    await field(page, 'Product').fill('Reading Lamp');
    await field(page, 'Price').fill('275000');
    await field(other, 'Product').fill('Private draft');
    await field(other, 'Price').fill('289000');
    const first = replies(page);
    const second = replies(other);
    const binding = () => page.locator('meta[name="flint-session-binding"]').getAttribute('content');
    const original = await binding();
    expect(original).toBeTruthy();
    // The issuer signs a one-minute token. Wait on the real server clock, not
    // Chromium timers. There is no polling endpoint or test-only refresh call.
    await pause(30_000);
    expect(existsSync(signal('refresh-started'))).toBe(false);
    await expect(field(page, 'Product')).toHaveValue('Reading Lamp');
    await page.locator('meta[name="csrf-token"]').evaluate(meta => { meta.content = 'stale'; });
    await save(page);
    await expect.poll(() => existsSync(signal('refresh-started')), { intervals: [30, 60, 120] }).toBe(true);
    try {
      await save(other);
      await expect.poll(() => second.map(r => r.status()), { intervals: [25, 50] }).toEqual([503]);
    } finally {
      writeFileSync(signal('refresh-release'), '');
    }
    expect(second[0].headers()['x-flint-auth-rejected']).toBe('sso-unavailable');
    await expect(section(other)).toContainText('SSO verification is temporarily unavailable.');
    await expect(section(other).getByRole('link', { name: 'Sign in again' })).toHaveAttribute('href', '/panel/login');
    await section(other).getByRole('link', { name: 'Sign in again' }).click();
    await other.getByRole('dialog', { name: 'Discard unsaved changes?' }).getByRole('button', { name: 'Cancel' }).click();
    await expect(section(page)).toContainText('Section saved.');
    expect(first.map(r => r.status())).toEqual([419, 200]);
    expect(first[0].headers()['x-flint-csrf-recovery']).toBe('same-session');
    expect(first[1].request().postDataJSON()).toEqual(first[0].request().postDataJSON());
    expect(first[1].request().postDataJSON().values).toEqual({ name: 'Reading Lamp' });
    expect(await binding()).toBe(original);
    await expect(field(page, 'Price')).toHaveValue('275000');
    await expect(field(other, 'Product')).toHaveValue('Private draft');
    await save(other);
    await expect(section(other)).toContainText('Reading Lamp');
    await expect(section(other)).toContainText('Private draft');
    expect(second.map(r => r.status())).toEqual([503, 409]);
    await expect(field(other, 'Price')).toHaveValue('289000');

    await revokeUpdate(browser, baseURL);
    await expect.poll(async () => (await page.request.get(target)).status()).toBe(403);
    await save(page, 'price');
    await expect.poll(() => first.map(r => r.status())).toEqual([419, 200, 403]);

    // Leave the second tab mounted, with its own price draft. A rejected old
    // submission must not run under the credentials of the next administrator.
    const exit = await context.newPage();
    await exit.goto('/panel');
    await exit.locator('.flint-account summary').click();
    await exit.getByRole('button', { name: 'Sign out', exact: true }).click();
    await expect(exit).toHaveURL(/\/panel\/login/);
    await page.close();
    other.on('dialog', dialog => dialog.accept());
    await save(other, 'price');
    await expect(other).toHaveURL(/\/panel\/login/);
    expect(second.map(r => r.status())).toEqual([503, 409, 419]);
    expect(second[2].headers()['x-flint-csrf-recovery']).toBe('session-changed');
    await signInOwner(other);
    await expect(field(other, 'Product')).toHaveValue('Reading Lamp');
    await expect(field(other, 'Price')).toHaveValue('250000');
    expect(second).toHaveLength(3);
    const stored = await other.evaluate(() => JSON.stringify([localStorage, sessionStorage, history.state]));
    expect(stored).not.toMatch(/Private draft|289000|275000/);
  });

test('a disconnect during rotation does not strand the next request', async ({ page }) => {
  await page.goto('/panel/login?lang=en&return_to=' + encodeURIComponent(catalog));
  const canceled = page.waitForResponse(r => new URL(r.url()).pathname === catalog);
  await page.getByRole('button', { name: 'Sign in with AuthHub', exact: true }).click();
  expect((await canceled).status()).toBe(503);
  const next = await page.goto(catalog);
  expect(next.status()).toBe(200);
  await expect(page.getByRole('row').filter({ hasText: 'Reading Lamp' })).toBeVisible();
});

test('an interrupted refresh stays closed until an explicit new SSO login', async ({ page }) => {
  if (test.info().project.name === 'vue') await page.setViewportSize({ width: 390, height: 844 });
  await page.goto('/panel/login?lang=en&return_to=' + encodeURIComponent(catalog));
  const blocked = page.waitForResponse(r => new URL(r.url()).pathname === catalog && r.status() === 503);
  await page.getByRole('button', { name: 'Sign in with AuthHub', exact: true }).click();
  const response = await blocked;
  expect(response.headers()['cache-control']).toContain('no-store');
  await expect(page.getByRole('heading', { name: 'We could not verify your SSO session.' })).toBeVisible();
  await expect(page.locator('code')).toHaveText(response.headers()['x-request-id']);
  await expect(page.getByRole('row')).toHaveCount(0);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  const login = page.getByRole('link', { name: 'Sign in again' });
  await expect(login).toHaveAttribute('href', '/panel/login?return_to=' + encodeURIComponent(catalog));
  if (process.env.FLINT_TEST_SSO_CAPTURE) {
    await page.screenshot({ path: join(process.env.FLINT_TEST_SSO_CAPTURE, test.info().project.name + '.png') });
  }
  const retry = page.waitForResponse(r => new URL(r.url()).pathname === catalog && r.status() === 503);
  await page.getByRole('link', { name: 'Retry' }).click();
  await retry;
  const json = await page.request.get(catalog, { headers: { Accept: 'application/json', 'X-Test-Check-Claim': '1' } });
  expect(json.status()).toBe(503);
  expect(await json.json()).toMatchObject({ loginUrl: '/panel/login', requestId: json.headers()['x-request-id'] });
  await page.goto(catalog + '?lang=ru');
  await expect(page.getByRole('heading', { name: 'Не удалось проверить вашу сессию SSO.' })).toBeVisible();
  await page.goto(catalog);
  await login.click();
  await page.getByRole('button', { name: 'Sign in with AuthHub', exact: true }).click();
  await expect(page).toHaveURL(catalog);
  await expect(page.getByRole('row').filter({ hasText: 'Reading Lamp' })).toBeVisible();
});
