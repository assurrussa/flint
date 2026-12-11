import { expect, test } from '@playwright/test';

test.use({ timezoneId: 'Asia/Yekaterinburg' });
const base = process.env.FLINT_TEST_MONITOR_BASE ?? '/admin';

test('queues and workflow details stay in the admin shell', async ({ page }) => {
  await page.goto(base + '/login?lang=en&theme=dark');
  await page.getByRole('link', { name: 'Set up the first administrator' }).click();
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill('monitor@example.test');
  await page.getByLabel('Password', { exact: true }).fill('monitor-browser-fixture');
  await page.getByLabel('Repeat password').fill('monitor-browser-fixture');
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await Promise.all([
    page.waitForURL('**' + base + '/login'),
    page.getByRole('button', { name: 'Create administrator' }).click(),
  ]);
  await page.goto(base + '/login?lang=en');
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill('monitor@example.test');
  await page.getByLabel('Password', { exact: true }).fill('monitor-browser-fixture');
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(new RegExp(base + '$'));
  await page.getByRole('button', { name: 'System. Switch to Light mode' }).click();
  await page.getByRole('button', { name: 'Light. Switch to Dark mode' }).click();
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'dark');

  await page.evaluate(() => { window.monitorNavigationMarker = true; });
  const nav = page.locator('#flint-sidebar').getByRole('group', { name: 'Monitoring' });
  const trail = page.getByRole('navigation', { name: 'Breadcrumbs' });
  const assertTrail = async (section, path, current) => {
    await expect(trail.getByRole('listitem')).toHaveCount(4);
    await expect(trail.getByText('Monitoring', { exact: true })).toBeVisible();
    await expect(trail.getByRole('link', { name: 'Home' })).toHaveAttribute('href', base);
    await expect(trail.getByRole('link', { name: section })).toHaveAttribute('href', base + path);
    await expect(trail.locator('[aria-current="page"]')).toHaveText(current);
  };
  await nav.getByRole('link', { name: 'Queues', exact: true }).click();
  await expect(page.locator('main h1')).toHaveText('Queues');
  const snapshots = page.getByRole('region', { name: 'Queue snapshots' });
  const snapshot = snapshots.getByRole('row').filter({ hasText: 'Outbox (demo fixture)' });
  await expect(snapshots.getByRole('row').filter({ hasText: 'Demo jobs' }).getByRole('cell').nth(2)).toHaveText('3');
  await expect(snapshots.getByRole('row').filter({ hasText: 'Demo jobs' }).getByRole('cell').nth(4)).toContainText('Dispatched at:');
  await expect(snapshot.getByRole('cell').nth(2)).toHaveText('4');
  await expect(snapshot.getByRole('cell').nth(3)).toHaveText('0');
  await expect(snapshot.getByRole('cell').nth(4)).toHaveText('Unavailable');
  await expect(snapshot.getByRole('button')).toHaveCount(0);
  if (process.env.FLINT_TEST_QUEUE_SCREENSHOT_DIR) {
    await snapshots.screenshot({ path: process.env.FLINT_TEST_QUEUE_SCREENSHOT_DIR + '/' + test.info().project.name + '.png' });
  }
  const queue = page.getByRole('region', { name: 'Queue depths at page load.' }).getByRole('row').filter({ hasText: 'Demo jobs' });
  await expect(queue.getByRole('cell').nth(1)).toHaveText('3');
  await expect(queue.getByRole('cell').nth(2)).toHaveText('2');
  await expect(page.locator('html')).toHaveAttribute('data-theme-mode', 'dark');

  await queue.getByRole('link', { name: 'Demo jobs' }).click();
  await expect(page.locator('main h1')).toHaveText('Demo jobs');
  await expect(page.getByRole('heading', { name: 'Queued tasks' })).toBeVisible();
  await assertTrail('Queues', '/queues', 'Queued tasks');
  await expect(page.getByRole('row').filter({ hasText: 'Application task' })).toHaveCount(5);
  await expect(page.getByRole('button', { name: 'Remove queued wake-up' })).toHaveCount(0);
  await expect(page.locator('#flint-sidebar')).toBeVisible();

  await trail.getByRole('link', { name: 'Queues', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(base + '/queues$'));
  expect(await page.evaluate(() => window.monitorNavigationMarker)).toBe(true);
  await page.goBack();
  await assertTrail('Queues', '/queues', 'Queued tasks');
  await page.evaluate(() => { window.monitorNavigationMarker = true; });
  await trail.getByRole('link', { name: 'Queues', exact: true }).click();
  await page.getByRole('link', { name: 'Default queue', exact: true }).click();
  const wake = page.getByRole('row').filter({ hasText: 'Workflow wake-up' });
  await expect(wake).toContainText('The workflow has finished; this wake-up does no work.');
  await expect(page.getByRole('columnheader', { name: 'Eligible from' })).toBeVisible();
  await expect(wake.locator('time')).toHaveAttribute('datetime', /Z$/);
  await expect(wake.locator('time')).toContainText('GMT+5');
  await expect(wake.getByText(/^In (?:\d+ h )?\d+ min$/)).toBeVisible();
  await expect(wake.getByRole('link', {name: 'Demo order'})).toBeVisible();
  await wake.getByRole('button', {name: 'Remove queued wake-up'}).click();
  await page.getByRole('button', {name: 'Cancel', exact: true}).click();
  await expect(wake).toBeVisible();
  await wake.getByRole('button', {name: 'Remove queued wake-up'}).click();
  await page.getByRole('button', {name: 'Remove', exact: true}).click();
  await expect(wake).toHaveCount(0);

  await nav.getByRole('link', { name: 'Workflows', exact: true }).click();
  await expect(page.locator('main h1')).toHaveText('Workflows');
  await page.getByRole('link', { name: 'Workflow summary', exact: true }).click();
  await expect(page.locator('main h1')).toHaveText('Workflow summary');
  await assertTrail('Workflows', '/workflows', 'Workflow summary');
  const emptyScenario = page.getByRole('row').filter({ hasText: 'Administrator invitation' });
  await expect(emptyScenario.getByRole('cell').nth(1)).toHaveText('0');
  const scenario = page.getByRole('row').filter({ hasText: 'Demo order' });
  await expect(scenario.getByRole('cell').nth(1)).toHaveText('4');
  await page.setViewportSize({ width: 390, height: 844 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
  await page.getByRole('link', { name: 'Last 7 days', exact: true }).click();
  await expect(page.getByRole('heading', { name: 'Current status of runs started in the last 7 days' })).toBeVisible();
  await assertTrail('Workflows', '/workflows', 'Workflow summary');
  await scenario.getByRole('link', { name: 'Demo order' }).click();
  await expect(page.locator('main h1')).toHaveText('Demo order');
  await page.setViewportSize({ width: 1280, height: 800 });
  const runs = page.getByRole('row').filter({ hasText: 'Demo order' });
  await expect(runs).toHaveCount(4);
  await runs.filter({ hasText: 'Failed' }).getByRole('link').click();
  await expect(page.locator('main h1')).toHaveText('Demo order');
  await assertTrail('Workflows', '/workflows', 'Workflow run');
  await expect(page.getByRole('row').filter({ hasText: 'Demo warehouse unavailable' })).toBeVisible();
  await page.getByRole('link', { name: 'Diagnostics', exact: true }).click();
  await expect(page.getByText(/Run ID:/)).toBeVisible();
  await assertTrail('Workflows', '/workflows', 'Diagnostics');
  expect(await page.evaluate(() => window.monitorNavigationMarker)).toBe(true);
  await page.goBack();
  await assertTrail('Workflows', '/workflows', 'Workflow run');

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
