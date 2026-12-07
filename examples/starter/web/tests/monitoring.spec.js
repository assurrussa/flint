import { expect, test } from '@playwright/test';

test('queues and workflow details stay in the admin shell', async ({ page }) => {
  await page.goto('/admin/login?lang=en&theme=dark');
  await page.getByRole('link', { name: 'Set up the first administrator' }).click();
  await page.getByLabel('Email', { exact: true }).fill('monitor@example.test');
  await page.getByLabel('Password', { exact: true }).fill('monitor-browser-fixture');
  await page.getByLabel('Repeat password').fill('monitor-browser-fixture');
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await page.getByRole('button', { name: 'Create administrator' }).click();
  await page.goto('/admin/login?lang=en');
  await page.getByLabel('Email', { exact: true }).fill('monitor@example.test');
  await page.getByLabel('Password', { exact: true }).fill('monitor-browser-fixture');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await page.getByRole('button', { name: 'System. Switch to Light mode' }).click();
  await page.getByRole('button', { name: 'Light. Switch to Dark mode' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'dark');

  await page.evaluate(() => { window.monitorNavigationMarker = true; });
  const nav = page.locator('#flint-sidebar');
  await nav.getByRole('link', { name: 'Queues', exact: true }).click();
  await expect(page.locator('main h1')).toHaveText('Queues');
  const queue = page.getByRole('row').filter({ hasText: 'Demo jobs' });
  await expect(queue.getByRole('cell').nth(1)).toHaveText('3');
  await expect(queue.getByRole('cell').nth(2)).toHaveText('2');
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'dark');

  await nav.getByRole('link', { name: 'Workflows', exact: true }).click();
  await expect(page.locator('main h1')).toHaveText('Workflows');
  const runs = page.getByRole('row').filter({ hasText: 'Demo order' });
  await expect(runs).toHaveCount(3);
  await runs.filter({ hasText: 'Failed' }).getByRole('link').click();
  await expect(page.locator('main h1')).toHaveText('Demo order');
  await expect(page.getByRole('row').filter({ hasText: 'Demo warehouse unavailable' })).toBeVisible();
  await page.getByRole('link', { name: 'Diagnostics', exact: true }).click();
  await expect(page.getByText(/Run ID:/)).toBeVisible();
  expect(await page.evaluate(() => window.monitorNavigationMarker)).toBe(true);

  await page.setViewportSize({ width: 390, height: 844 });
  await page.getByRole('button', { name: 'Open navigation' }).click();
  await page.getByRole('dialog', { name: 'Navigation' }).getByRole('link', { name: 'Queues', exact: true }).click();
  await expect(page.locator('main h1')).toHaveText('Queues');
  await expect(page.getByRole('dialog', { name: 'Navigation' })).not.toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.locator(".flint-locale summary").click();
  await page.getByRole("button", { name: "Русский", exact: true }).click();
  await expect(page.locator("main h1")).toHaveText("Очереди");
  await expect(page.getByRole("columnheader", { name: "Отложено" })).toBeVisible();
});
