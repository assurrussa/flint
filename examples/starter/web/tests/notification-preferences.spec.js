import { expect, test } from '@playwright/test';

import { field, signIn } from './support.js';

test('my profile routes each event without disclosing or redirecting destinations', async ({ page }) => {
  test.skip(!process.env.FLINT_TEST_PREFERENCES, 'requires the in-process synthetic test channel');
  await page.setViewportSize({ width: 375, height: 812 });
  await signIn(page);
  await page.goto('/admin/settings/profile');
  await page.getByRole('main').getByRole('link', { name: 'Settings', exact: true }).click();
  await page.getByRole('link', { name: 'Notifications', exact: true }).click();
  await expect(page).toHaveTitle('Notifications · Flint');
  await expect(page.locator('head link[rel="icon"]')).toHaveAttribute('href', '/favicon.ico');
  const report = page.getByRole('combobox', { name: 'Channel for Weekly report' });
  await expect(report).toHaveValue('default');
  await expect(page.locator('body')).not.toContainText('@example.test');
  await expect(page.getByRole('combobox', { name: 'Channel for Billing receipt' }).getByRole('option', { name: 'Off' })).toHaveCount(0);
  const save = report.locator('xpath=ancestor::form').getByRole('button', { name: 'Save' });
  for (const channel of ['telegram', 'off', 'default']) {
    await report.selectOption(channel);
    await save.click();
    await expect(page.getByRole('status')).toHaveText('Preference saved.');
    await page.reload();
    await expect(report).toHaveValue(channel);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBeTruthy();
  await page.getByRole('button', { name: 'Send Telegram test' }).click();
  await expect(page.getByRole('status')).toContainText('test');
  const second = page.waitForResponse(r => r.url().endsWith('/settings/notifications/test'));
  await page.getByRole('button', { name: 'Send Telegram test' }).click();
  expect((await second).status()).toBe(429);
});


test('native notification navigation uses the canvas link color in each mode', async ({ page }) => {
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
  await expect(page).toHaveTitle('Notifications · Flint Example Studio');
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'system');
  for (const { mode, canvas } of themes) {
    await page.emulateMedia({ colorScheme: mode });
    await expect(page.locator('body')).toHaveCSS('background-color', canvas);
    for (const name of ['Profile', 'Home']) {
      const link = page.getByRole('navigation').getByRole('link', { name, exact: true });
      const contrast = await link.evaluate(element => {
        const luminance = color => color.match(/\d+(?:\.\d+)?/g).slice(0, 3).map(Number)
          .map(value => value / 255)
          .map(value => value <= .04045 ? value / 12.92 : ((value + .055) / 1.055) ** 2.4)
          .reduce((sum, value, i) => sum + value * [.2126, .7152, .0722][i], 0);
        const ink = luminance(getComputedStyle(element).color);
        const canvas = luminance(getComputedStyle(document.body).backgroundColor);
        return (Math.max(ink, canvas) + .05) / (Math.min(ink, canvas) + .05);
      });
      expect(contrast, `${name} link in ${mode} mode`).toBeGreaterThanOrEqual(4.5);
    }
  }
});
