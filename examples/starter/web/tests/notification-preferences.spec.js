import { openSettingsSections } from './settings-navigation.js';
import { expect, test } from '@playwright/test';

import { field, signIn } from './support.js';

const independent = process.env.FLINT_TEST_INDEPENDENT_AUTH === '1';
const notifications = '/admin/settings/notifications';

test('my profile routes each event without disclosing or redirecting destinations', async ({ page }) => {
  test.skip(!process.env.FLINT_TEST_PREFERENCES || independent, 'requires the host-login synthetic fixture');
  await page.setViewportSize({ width: 375, height: 812 });
  await signIn(page);
  await page.goto('/admin/settings/profile');
  await page.getByRole('main').getByRole('link', { name: 'Settings', exact: true }).click();
  await page.evaluate(() => { window.notificationDocumentMarker = true; });
  const visit = page.waitForResponse(response =>
    new URL(response.url()).pathname === '/admin/settings/notifications' && response.headers()['x-inertia'] === 'true');
  await openSettingsSections(page);
  await page.getByRole('link', { name: 'Notifications', exact: true }).click();
  await expect(page).toHaveTitle('Notifications');
  expect(await page.evaluate(() => !!window.notificationDocumentMarker)).toBe(true);
  await expect(page.getByRole('link', { name: 'Back to settings', exact: true })).toBeVisible();
  await expect(page.getByRole('navigation', { name: 'Breadcrumbs' }).getByText('Notifications', { exact: true }))
    .toHaveAttribute('aria-current', 'page');
  await expect(page.locator('.flint-settings-nav a[aria-current=page]')).toHaveText('Notifications');
  await expect(page.locator('head link[rel="icon"]')).toHaveAttribute('href', '/favicon.ico');
  const report = page.getByRole('combobox', { name: 'Channel for Weekly report' });
  await expect(report).toHaveValue('default');
  await expect(page.locator('body')).not.toContainText('@example.test');
  const encoded = await (await visit).text();
  expect(JSON.parse(encoded).component).toBe('Flint/Settings/Notifications');
  expect(encoded).not.toContain('@example.test');
  expect(encoded).not.toContain('synthetic:');
  await expect(page.getByRole('combobox', { name: 'Channel for Billing receipt' }).getByRole('option', { name: 'Off' })).toHaveCount(0);
  const save = report.locator('xpath=ancestor::form').getByRole('button', { name: 'Save' });
  // A cancelled visit never starts and must leave the form usable.
  await page.evaluate(() => {
    document.addEventListener('inertia:before', event => event.preventDefault(), { once: true });
  });
  await save.click();
  await expect(save).toBeEnabled();

  for (const channel of ['telegram', 'off', 'default']) {
    await report.selectOption(channel);
    await page.evaluate(() => { window.notificationDocumentMarker = true; });
    const saveRequest = page.waitForRequest(request => request.method() === 'POST' &&
      new URL(request.url()).pathname === '/admin/settings/notifications');
    await save.click();
    const request = await saveRequest;
    expect(request.headers()['content-type']).toMatch(/^application\/x-www-form-urlencoded/i);
    expect(new URLSearchParams(request.postData()).get('channel')).toBe(channel);
    await expect(page.getByRole('status')).toHaveText('Preference saved.');
    expect(await page.evaluate(() => !!window.notificationDocumentMarker)).toBe(true);
    await page.reload();
    await expect(report).toHaveValue(channel);
    await expect(page.getByText('Preference saved.')).toHaveCount(0);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy();
  await page.getByRole('link', { name: 'Back to settings' }).click();
  await openSettingsSections(page);
  await page.getByRole('link', { name: 'Project appearance', exact: true }).click();
  await page.getByRole('radio', { name: 'Violet', exact: true }).check();
  await openSettingsSections(page);
  await page.getByRole('navigation', { name: 'Settings' }).getByRole('link', { name: 'Notifications' }).click();
  await page.getByRole('button', { name: 'Send Telegram test' }).click();
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await expect(page.getByRole('status')).toContainText('test');
  const second = page.waitForResponse(r => r.url().endsWith('/settings/notifications/test'));
  await page.getByRole('button', { name: 'Send Telegram test' }).click();
  expect((await second).status()).toBe(429);
  await expect(page.getByRole('alert')).toContainText('Try again in a minute.');
  await page.getByRole('link', { name: 'Back to settings' }).click();
  await openSettingsSections(page);
  await page.getByRole('link', { name: 'Project appearance', exact: true }).click();
  await expect(page.getByRole('radio', { name: 'Violet', exact: true })).toBeChecked();
});


test('notification settings use the host brand and both project appearance modes', async ({ page }) => {
  test.skip(!process.env.FLINT_TEST_PREFERENCES || independent, 'requires the host-login synthetic fixture');
  await signIn(page);
  await page.goto('/admin/settings/appearance');
  const modes = page.getByRole('group', { name: 'Colors for mode' });
  const themes = [
    { mode: 'light', name: 'Light', color: '#000000', canvas: 'rgb(0, 0, 0)' },
    { mode: 'dark', name: 'Dark', color: '#FFFFFF', canvas: 'rgb(255, 255, 255)' },
  ];
  for (const { name, color } of themes) {
    await modes.getByRole('button', { name, exact: true }).click();
    await field(page, 'Link color').fill(color);
    await field(page, 'Page background').selectOption('solid');
    await field(page, 'Background color').fill(color);
    await page.getByRole('slider', { name: 'Background intensity' }).press('End');
  }
  const saved = page.waitForResponse(response => response.request().method() === 'PATCH' &&
    new URL(response.url()).pathname === '/admin/settings/appearance');
  await page.getByRole('button', { name: 'Apply', exact: true }).click();
  expect((await saved).ok()).toBe(true);

  await page.getByLabel('Brand name').fill('Flint Example Studio');
  const branded = page.waitForResponse(response => response.request().method() === 'POST' &&
    new URL(response.url()).pathname === '/admin/settings/brand');
  await page.getByRole('button', { name: 'Save brand' }).click();
  expect((await branded).status()).toBe(303);
  await expect(page.getByRole('link', { name: 'Flint Example Studio', exact: true })).toBeVisible();

  await page.goto('/admin/settings/notifications');
  await expect(page).toHaveTitle('Notifications');
  await expect(page.getByRole('link', { name: 'Flint Example Studio', exact: true })).toBeVisible();
  await expect(page.getByRole('link', { name: 'Back to settings' })).toBeVisible();
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'system');
  for (const { mode, canvas } of themes) {
    await page.emulateMedia({ colorScheme: mode });
    await expect(page.locator('html')).toHaveCSS('background-color', canvas);
  }
});

test('notification submission recovers same-session CSRF and signs in again after cross-tab logout', async ({ context, page }) => {
  test.skip(!process.env.FLINT_TEST_PREFERENCES || !independent, 'requires the independent-auth synthetic fixture');
  const email = 'owner@example.test';
  const password = 'starter-prefs-example';
  const login = async target => {
    await target.getByLabel('Email', { exact: true }).fill(email);
    await target.getByLabel('Password', { exact: true }).fill(password);
    await target.getByRole('button', { name: 'Sign in to your account', exact: true }).click();
  };
  await page.goto('/admin/login?lang=en');
  await page.getByRole('link', { name: 'Set up the first administrator' }).click();
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Repeat password', { exact: true }).fill(password);
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await Promise.all([
    page.waitForURL('**/admin/login'),
    page.getByRole('button', { name: 'Create administrator' }).click(),
  ]);
  await page.goto('/admin/login?lang=en');
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await login(page);
  await expect(page).toHaveURL(/\/admin$/);

  await page.goto(notifications);
  const binding = await page.locator('meta[name="flint-session-binding"]').getAttribute('content');
  expect(binding).toBeTruthy();
  const choice = page.getByRole('combobox', { name: 'Channel for Weekly report' });
  const save = choice.locator('xpath=ancestor::form').getByRole('button', { name: 'Save' });
  const posts = [];
  const isPost = request => request.method() === 'POST' && new URL(request.url()).pathname === notifications;
  page.on('request', request => { if (isPost(request)) posts.push(request); });
  await page.locator('meta[name="csrf-token"]').evaluate(meta => { meta.content = 'stale'; });
  await choice.selectOption('telegram');
  const stale = page.waitForResponse(response => isPost(response.request()) && response.status() === 419);
  await save.click();
  expect((await stale).headers()['x-flint-csrf-recovery']).toBe('same-session');
  await expect(page.getByRole('status')).toHaveText('Preference saved.');
  expect(posts).toHaveLength(2);
  expect(posts.map(request => request.headers()['x-flint-session-binding'])).toEqual([binding, binding]);
  expect(posts.map(request => new URLSearchParams(request.postData()).get('channel'))).toEqual(['telegram', 'telegram']);
  expect(posts[1].headers()['x-csrf-token']).not.toBe('stale');

  const other = await context.newPage();
  try {
    await other.goto('/admin');
    await other.locator('.flint-account summary').click();
    await other.getByRole('button', { name: 'Sign out', exact: true }).click();
    await expect(other).toHaveURL(/\/admin\/login/);
    await choice.selectOption('off');
    const changed = page.waitForResponse(response => isPost(response.request()) &&
      response.headers()['x-flint-csrf-recovery'] === 'session-changed');
    await save.click();
    expect([401, 419]).toContain((await changed).status());
    await expect(page.getByRole('heading', { name: 'Sign in to your account' })).toBeVisible();
    await login(page);
    await expect(page).toHaveURL(new RegExp(notifications + '$'));
    await expect(choice).toHaveValue('telegram');
    expect(posts).toHaveLength(3);
  } finally {
    await other.close();
  }
});
