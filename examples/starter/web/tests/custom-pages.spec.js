import { expect, test } from '@playwright/test';

import { signIn } from './support.js';

const panel = '/office';
const analytics = panel + '/analytics';
const reviews = panel + '/reviews';
const bell = page => page.getByRole('button', { name: 'Notifications', exact: true });
const menu = page => page.getByRole('navigation', { name: 'Administration' });
const reviewLink = page => menu(page).getByRole('link', { name: 'Reviews', exact: true });

async function approvalStatus(page, id) {
  const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
  return (await page.request.post(reviews + '/' + id + '/approve', {
    headers: { Accept: 'application/json', 'X-CSRF-TOKEN': token }, data: {},
  })).status();
}

if (process.env.FLINT_TEST_CUSTOM_PAGES === '1') {
  test('the unmodified SDK scaffold discovers custom pages without CRUD', async ({ page }) => {
    await page.goto(analytics);
    await expect(page).toHaveURL(/\/login$/);
    await signIn(page);
    await page.getByRole('link', { name: 'Open Flint admin' }).click();
    await expect(page).toHaveURL(panel);
    await menu(page).getByRole('link', { name: 'Analytics' }).click();
    await expect(page).toHaveURL(analytics);
    await expect(page.locator('.flint-layout')).toHaveCount(1);
    await expect(page.getByRole('heading', { name: 'Analytics' })).toBeVisible();
    await expect(page.getByText('Visits to the public site, grouped by day and source.')).toBeVisible();
    await expect(page.locator('.report-total')).toHaveText('630');
    const chart = page.getByRole('radiogroup', { name: 'Daily visits' });
    const bars = chart.getByRole('radio');
    await expect(bars).toHaveCount(7);
    await expect(bars.first()).toHaveAccessibleName('7 days ago · 71 visits');
    await bars.first().press('ArrowRight');
    await expect(bars.nth(1)).toBeChecked();
    await expect(page.locator('.report-day')).toHaveText('6 days ago · 95 visits');
    const reload = page.getByRole('button', { name: 'Refresh report' });
    await reload.focus();
    await expect(page.getByRole('tooltip', { name: 'Reload the selected period' })).toBeVisible();
    await reload.press('Escape');
    await expect(page.getByRole('tooltip', { name: 'Reload the selected period' })).toBeHidden();
    await expect(page.getByRole('listitem').filter({ hasText: 'Search' })).toContainText('340');
    const refresh = page.waitForResponse(analytics + '/metrics?period=fortnight');
    await page.getByLabel('Period').selectOption('fortnight');
    expect((await refresh).ok()).toBe(true);
    await expect(page.locator('.report-total')).toHaveText('994');
    await expect(bars).toHaveCount(14);
    await expect(bars.first()).toHaveAccessibleName('14 days ago · 42 visits');
    await expect(bars.first()).toBeChecked();
    await page.setViewportSize({ width: 320, height: 740 });
    const reloadSize = await reload.boundingBox();
    expect(Math.min(reloadSize.width, reloadSize.height)).toBeGreaterThanOrEqual(44);
    await bars.last().check();
    await expect(page.locator('.report-day')).toHaveText('Yesterday · 90 visits');
    expect(await bars.evaluateAll(items => items.every(item => item.offsetWidth >= 44))).toBe(true);
    expect(await chart.evaluate(element => element.scrollLeft)).toBeGreaterThan(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
    await expect(page.getByRole('listitem').filter({ hasText: 'Search' })).toContainText('536');
    await expect(page).toHaveURL(analytics);
    await page.route('**/analytics/metrics?period=fortnight', route => route.fulfill({ status: 503, json: {} }), { times: 1 });
    await reload.click();
    await expect(page.getByRole('alert')).toContainText('Could not refresh visits');
    await expect(bars.last()).toBeChecked();
    await reload.click();
    await expect(page.getByRole('alert')).toHaveCount(0);
    await expect(reload).toBeEnabled();
    await page.route('**/analytics/metrics?period=week', route => route.fulfill({
      json: { period: 'week', total: 0, daily: [], peak: 0, sources: [] },
    }), { times: 1 });
    await page.getByLabel('Period').selectOption('week');
    await expect(page.getByText('No visits for this period.')).toBeVisible();
    await expect(page.getByText('No traffic sources.')).toBeVisible();
    expect((await page.request.get(analytics + '/metrics?period=bad')).status()).toBe(422);
    expect((await page.request.get(panel + '/categories')).status()).toBe(404);
    expect((await page.request.get('/admin/analytics')).status()).toBe(404);
  });

  test('custom moderation, badges, personal history and direct access', async ({ page, browser, baseURL }) => {
    await signIn(page);
    await page.goto(analytics);
    await expect(reviewLink(page)).toHaveAttribute('aria-description', '2');
    await reviewLink(page).click();
    const table = page.getByRole('table', { name: 'Review queue' });
    await expect(table.getByRole('row')).toHaveCount(3);
    await expect(table).not.toContainText('Private team review');
    const first = table.getByRole('row').filter({ hasText: 'A quiet workspace' });
    await first.getByRole('link').click();
    await expect(page).toHaveURL(reviews + '/1');
    await expect(page.locator('.flint-layout')).toHaveCount(1);
    await expect(page.getByRole('navigation', { name: 'Breadcrumbs' })).toContainText('Review details');
    await expect(reviewLink(page)).toHaveAttribute('aria-current', 'page');
    await expect(page.getByText('Alex Rivera · Pending')).toBeVisible();
    await page.getByRole('link', { name: 'Back to reviews' }).click();
    await expect(page).toHaveURL(reviews);
    expect((await page.request.get(reviews + '/3')).status()).toBe(404);
    expect(await approvalStatus(page, 3)).toBe(404);
    await first.getByRole('button', { name: 'Approve' }).click();
    await expect(first).toContainText('Published');
    await expect(page.locator('.flint-notification')).toContainText('Review approved.');
    await expect(reviewLink(page)).toHaveAttribute('aria-description', '1');
    await expect(bell(page).locator('strong')).toHaveText('1');
    await expect(bell(page)).toHaveAttribute('aria-description', 'Unread notifications · 1');
    await page.emulateMedia({ forcedColors: 'active' });
    await expect(bell(page).locator('strong')).toHaveCSS('border-top-style', 'solid');
    await expect(bell(page).locator('strong')).toBeVisible();
    await page.emulateMedia({ forcedColors: 'none' });
    expect(await approvalStatus(page, 1)).toBe(409);
    await bell(page).click();
    await expect(page.locator('.flint-inbox-heading strong')).toHaveText('Notifications Unread 1');
    const notice = 'Published · A quiet workspace';
    await page.getByRole('link', { name: notice }).click();
    await expect(page).toHaveURL(reviews + '/1');
    await expect(page.getByText('Alex Rivera · Published')).toBeVisible();
    await expect(bell(page).locator('strong')).toHaveText('1');

    const editor = await browser.newPage({ baseURL });
    try {
      await signIn(editor, 'editor@example.test');
      await editor.goto(analytics);
      await expect(editor.getByRole('heading', { name: 'Analytics' })).toBeVisible();
      await expect(reviewLink(editor)).toHaveCount(0);
      expect((await editor.request.get(reviews)).status()).toBe(403);
      expect((await editor.request.get(reviews + '/1')).status()).toBe(403);
      expect(await approvalStatus(editor, 2)).toBe(403);
      await bell(editor).click();
      await expect(editor.getByText('No notifications yet.')).toBeVisible();
    } finally {
      await editor.close();
    }

    // A fresh browser session for the same owner sees the original notice.
    const owner = await browser.newPage({ baseURL });
    try {
      await signIn(owner);
      await owner.goto(analytics);
      await bell(owner).click();
      await owner.getByRole('link', { name: 'All notifications' }).click();
      await expect(owner).toHaveURL(panel + '/notifications');
      const history = owner.getByRole('main');
      await expect(history.getByRole('link', { name: notice })).toBeVisible();
      await expect(history.locator('.flint-inbox-list li')).toHaveCount(1);
      const filter = history.getByRole('button', { name: 'Unread', exact: true });
      await filter.click();
      await expect(filter).toHaveAttribute('aria-pressed', 'true');

      // The second delivery arrives after the owner's history was loaded.
      // Marking all on that page must leave the newer notice unread.
      await page.getByRole('link', { name: 'Back to reviews' }).click();
      const second = table.getByRole('row').filter({ hasText: 'Great coffee' });
      await second.getByRole('button', { name: 'Approve' }).click();
      await expect(second).toContainText('Published');
      await history.getByRole('button', { name: 'Mark all as read' }).click();
      await expect(history.getByRole('link', { name: 'Published · Great coffee' })).toBeVisible();
      await expect(history.getByRole('link', { name: notice })).toHaveCount(0);
      await expect(bell(owner).locator('strong')).toHaveText('1');
      await history.getByRole('button', { name: 'Mark as read' }).click();
      await expect(history.getByText('No unread notifications.')).toBeVisible();
      await expect(bell(owner).locator('strong')).toHaveCount(0);
      await owner.reload();
      await expect(history.getByRole('link', { name: notice })).toBeVisible();
      await expect(history.locator('.flint-inbox-list li')).toHaveCount(2);
      await expect(history.getByRole('button', { name: 'Mark as read' })).toHaveCount(0);
    } finally {
      await owner.close();
    }
  });
}
