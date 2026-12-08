import { expect, test } from '@playwright/test';

import { field, signIn } from './support.js';

test('my profile routes each event without disclosing or redirecting destinations', async ({ page }) => {
  test.skip(!process.env.FLINT_TEST_PREFERENCES, 'requires the in-process synthetic test channel');
  await page.setViewportSize({ width: 375, height: 812 });
  await signIn(page);
  await page.goto('/admin/settings/profile');
  await page.getByRole('main').getByRole('link', { name: 'Settings', exact: true }).click();
  await page.evaluate(() => { window.notificationDocumentMarker = true; });
  const visit = page.waitForResponse(response =>
    new URL(response.url()).pathname === '/admin/settings/notifications' && response.headers()['x-inertia'] === 'true');
  await page.getByRole('link', { name: 'Notifications', exact: true }).click();
  await expect(page).toHaveTitle('Notifications');
  expect(await page.evaluate(() => !!window.notificationDocumentMarker)).toBe(true);
  await expect(page.getByRole('link', { name: 'Back to settings', exact: true })).toBeVisible();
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
  await page.getByRole('button', { name: 'Send Telegram test' }).click();
  await expect(page.getByRole('status')).toContainText('test');
  const second = page.waitForResponse(r => r.url().endsWith('/settings/notifications/test'));
  await page.getByRole('button', { name: 'Send Telegram test' }).click();
  expect((await second).status()).toBe(429);
  await expect(page.getByRole('alert')).toContainText('Try again in a minute.');
});


test('notification settings use the host brand and both project appearance modes', async ({ page }) => {
  test.skip(!process.env.FLINT_TEST_PREFERENCES, 'requires the in-process synthetic preferences fixture');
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
