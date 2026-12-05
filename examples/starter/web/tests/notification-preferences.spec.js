import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

test('my profile routes each event without disclosing or redirecting destinations', async ({ page }) => {
  test.skip(!process.env.FLINT_TEST_PREFERENCES, 'requires the in-process synthetic test channel');
  await page.setViewportSize({ width: 375, height: 812 });
  await signIn(page);
  await page.goto('/admin/settings/profile');
  await page.getByRole('main').getByRole('link', { name: 'Settings', exact: true }).click();
  await page.getByRole('link', { name: 'Notifications', exact: true }).click();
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
