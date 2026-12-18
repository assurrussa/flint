import { expect, test } from '@playwright/test';

const link = (scope, name) => scope.getByRole('link', { name, exact: true });

async function capture(page, info, screen) {
  const dir = process.env.FLINT_TEST_MINIMAL_SCREENSHOTS;
  if (!dir) return;
  await page.mouse.move(0, 0);
  await page.evaluate(() => document.fonts.ready);
  await page.screenshot({ path: `${dir}/${info.project.name}-${screen}.png`, animations: 'disabled' });
}

test('a Laravel website mounts Flint and can remove its optional module', async ({ page }, info) => {
  const enabled = !info.project.name.endsWith('-bare');
  await page.goto('/');
  await expect(page.getByRole('heading', { name: 'My Laravel app' })).toBeVisible();
  await expect(link(page, 'About')).toHaveCount(enabled ? 1 : 0);
  await expect(link(page, 'Open Flint')).toHaveAttribute('href', '/office');
  await link(page, 'Open Flint').click();
  await expect(page).toHaveURL('/login');
  await page.getByLabel('Preview password').fill(process.env.FLINT_MINIMAL_PASSWORD);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL('/office');
  await expect(page.getByRole('main')).toBeVisible();
  if (!enabled) {
    await expect(page.locator('a[href="/office/about"]')).toHaveCount(0);
    await expect(page.getByText('Quick links')).toHaveCount(0);
    expect((await page.request.get('/office/about')).status()).toBe(404);
    return;
  }

  const nav = page.getByRole('navigation', { name: 'Administration' });
  await expect(page.getByRole('heading', { name: 'Resources' })).toHaveCount(0);
  await expect(page.getByText('No data yet.')).toHaveCount(0);
  const shortcut = link(page.getByRole('main'), 'About this panel');
  await expect(link(nav, 'About')).toHaveAttribute('href', '/office/about');
  await expect(shortcut).toHaveAttribute('href', '/office/about');
  await capture(page, info, 'dashboard');

  const reloads = [];
  page.on('request', request => {
    if (request.isNavigationRequest() && request.frame() === page.mainFrame()) reloads.push(request.url());
  });
  await shortcut.click();
  await expect(page).toHaveURL('/office/about');
  await expect(page.getByRole('heading', { name: 'About this panel' })).toBeVisible();
  const crumbs = page.getByRole('navigation', { name: 'Breadcrumbs' });
  await expect(crumbs.getByText('About', { exact: true })).toBeVisible();
  await expect(link(page.getByRole('main'), 'Home')).toHaveCount(1);
  await capture(page, info, 'about');
  await link(crumbs, 'Home').click();
  await expect(page).toHaveURL('/office');
  await page.keyboard.press('Control+k');
  const search = page.getByRole('dialog', { name: 'Search administration' });
  await search.getByRole('combobox', { name: 'Search pages' }).fill('About');
  await expect(search.getByRole('option', { selected: true })).toHaveAttribute('href', '/office/about');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL('/office/about');
  expect(reloads).toEqual([]);
  await page.goto('/');
  await link(page, 'About').click();
  await expect(page).toHaveURL('/office/about');
});
